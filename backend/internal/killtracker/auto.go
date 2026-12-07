package killtracker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"
)

// Built-in event counters are armed automatically: ReconcilePresets keeps a
// row for every preset counter, and the overlay only shows the ones under way
// in the current zone (Counter.Active). Each row's Def.Enabled stays the
// user's own per-row choice; the master and per-preset switches never write
// it, they only gate whether the row is effectively enabled.

// activeStaleAfter is how long a built-in counter with no clock stays on the
// overlay after its last change.
const activeStaleAfter = 30 * time.Minute

// activeMinCount keeps a single stray kill of a mob that shares a preset mob
// name from popping an event onto the overlay.
const activeMinCount = 2

// activityTick is how often the engine rechecks clock expiry and staleness.
const activityTick = 30 * time.Second

// ErrBuiltIn is returned when deleting a built-in (Auto) counter. They are
// turned off instead, or ReconcilePresets would bring them back.
var ErrBuiltIn = errors.New("built-in event counters can be turned off, not deleted")

// AutoSettings are the switches for built-in event counters
// (config.KillCounters).
type AutoSettings struct {
	Off             bool     // master switch off: no built-in counter runs
	DisabledPresets []string // preset keys switched off
	AlertMode       string   // AlertMode* below
}

// When built-in counters alert (AutoSettings.AlertMode).
const (
	AlertModeOverlay = ""       // only while the Kill Counters overlay is open
	AlertModeAlways  = "always" // always
	AlertModeOff     = "off"    // never
)

// NormalizeAlertMode maps unknown values to the default.
func NormalizeAlertMode(m string) string {
	switch m {
	case AlertModeAlways, AlertModeOff:
		return m
	}
	return AlertModeOverlay
}

// SetAutoSettings applies the built-in event switches and broadcasts.
func (e *Engine) SetAutoSettings(s AutoSettings) {
	off := map[string]bool{}
	for _, k := range s.DisabledPresets {
		off[k] = true
	}
	mode := NormalizeAlertMode(s.AlertMode)
	e.mu.Lock()
	same := e.autoOff == s.Off && len(off) == len(e.disabledPresets) &&
		e.alertMode == mode
	for k := range off {
		same = same && e.disabledPresets[k]
	}
	e.autoOff = s.Off
	e.disabledPresets = off
	e.alertMode = mode
	e.mu.Unlock()
	if !same {
		e.broadcast()
	}
}

// effectiveLocked reports whether a counter listens to the log: its own
// Enabled, and for a built-in counter the master and preset switches too.
func (e *Engine) effectiveLocked(c *Counter) bool {
	if !c.Def.Enabled {
		return false
	}
	if !c.Def.Auto {
		return true
	}
	return !e.autoOff && !e.disabledPresets[c.Def.Preset]
}

// activeLocked reports whether a counter belongs on the overlay right now.
// Hand-made counters show whenever they're on and in zone. Built-in ones
// also need the event under way: a live clock, or at least activeMinCount
// kills with a change in the last activeStaleAfter.
func (e *Engine) activeLocked(c *Counter, now time.Time) bool {
	if !e.effectiveLocked(c) || !e.zoneOKLocked(c) {
		return false
	}
	if !c.Def.Auto {
		return true
	}
	if c.ClockStartedAt != 0 && c.Def.Clock != nil &&
		now.Unix() < c.ClockStartedAt+int64(c.Def.Clock.DurationSecs) {
		return true
	}
	return c.Count >= activeMinCount && now.Sub(time.Unix(c.UpdatedAt, 0)) < activeStaleAfter
}

// activitySigLocked is the set of active counter ids, for change detection.
func (e *Engine) activitySigLocked(now time.Time) string {
	var ids []string
	for _, c := range e.counters {
		if e.activeLocked(c, now) {
			ids = append(ids, c.Def.ID)
		}
	}
	return strings.Join(ids, ",")
}

// Run rechecks activity every activityTick until ctx ends, so a clock that
// runs out or an event that goes stale leaves the overlay without waiting
// for the next kill or log line.
func (e *Engine) Run(ctx context.Context) {
	t := time.NewTicker(activityTick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			e.tick()
		}
	}
}

// tick broadcasts when any counter's active flag flipped since the last
// broadcast.
func (e *Engine) tick() {
	e.mu.Lock()
	changed := e.activitySigLocked(e.now()) != e.lastActivity
	e.mu.Unlock()
	if changed {
		e.broadcast()
	}
}

// presetIdentity is the immutable key of a built-in row.
func presetIdentity(preset, counter string) string { return preset + "/" + counter }

// matchLegacyPresetCounter finds the preset counter a row installed by an
// older build (Preset set, no PresetCounter) came from: by name, else by a
// non-empty identical mob set or pattern with exactly one candidate.
func matchLegacyPresetCounter(def CounterDef) (string, bool) {
	p, ok := presetByKey(def.Preset)
	if !ok {
		return "", false
	}
	for _, pc := range p.Counters {
		if pc.Name == def.Name {
			return pc.PresetCounter, true
		}
	}
	mobs := mobKey(def.Mobs)
	var found []string
	for _, pc := range p.Counters {
		if (mobs != "" && mobs == mobKey(pc.Mobs)) || (def.Pattern != "" && def.Pattern == pc.Pattern) {
			found = append(found, pc.PresetCounter)
		}
	}
	if len(found) != 1 {
		return "", false
	}
	return found[0], true
}

func mobKey(mobs []string) string {
	var out []string
	for _, m := range mobs {
		if m = strings.ToLower(strings.TrimSpace(m)); m != "" {
			out = append(out, m)
		}
	}
	sort.Strings(out)
	return strings.Join(out, "\x00")
}

// ReconcilePresets keeps one built-in row per preset counter. Legacy rows
// get their identity (once); existing rows are adopted untouched apart from
// the Auto flag; missing rows are created enabled. Repeat-safe: identities
// never change, so renamed or disabled rows are never duplicated.
func (e *Engine) ReconcilePresets() error {
	e.mu.Lock()
	claimed := map[string]bool{}
	var dirty []*Counter
	// Rows that already have an identity claim it first.
	for _, c := range e.counters {
		if c.Def.Preset == "" || c.Def.PresetCounter == "" {
			continue
		}
		id := presetIdentity(c.Def.Preset, c.Def.PresetCounter)
		if claimed[id] {
			// A duplicate: it stays a hand-made counter.
			c.Def.PresetCounter, c.Def.Auto = "", false
			dirty = append(dirty, c)
			continue
		}
		claimed[id] = true
		if !c.Def.Auto {
			c.Def.Auto = true
			dirty = append(dirty, c)
		}
	}
	// Legacy rows from the old install-a-preset flow.
	for _, c := range e.counters {
		if c.Def.Preset == "" || c.Def.PresetCounter != "" {
			continue
		}
		slug, ok := matchLegacyPresetCounter(c.Def)
		if !ok || claimed[presetIdentity(c.Def.Preset, slug)] {
			if c.Def.Auto {
				c.Def.Auto = false
				dirty = append(dirty, c)
			}
			continue
		}
		claimed[presetIdentity(c.Def.Preset, slug)] = true
		c.Def.PresetCounter, c.Def.Auto = slug, true
		dirty = append(dirty, c)
	}
	for _, c := range dirty {
		e.persistLocked(c)
	}
	e.mu.Unlock()

	var errs []error
	for _, p := range Presets() {
		for _, def := range p.Counters {
			if claimed[presetIdentity(p.Key, def.PresetCounter)] {
				continue
			}
			def.Preset, def.Auto, def.Enabled = p.Key, true, true
			def, err := Validate(def)
			if err != nil {
				errs = append(errs, fmt.Errorf("preset %s: %w", p.Key, err))
				continue
			}
			if _, err := e.Create(def); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if len(dirty) > 0 {
		e.broadcast()
	}
	if len(errs) > 0 {
		slog.Warn("killtracker: reconcile presets", "errs", errors.Join(errs...))
		return errors.Join(errs...)
	}
	return nil
}

// EnablePreset turns every row of one built-in preset on (the page's
// "Enable all rows" action for a partly-on preset).
func (e *Engine) EnablePreset(key string) error {
	e.mu.Lock()
	n := 0
	for _, c := range e.counters {
		if c.Def.Auto && c.Def.Preset == key {
			n++
			if !c.Def.Enabled {
				c.Def.Enabled = true
				e.persistLocked(c)
			}
		}
	}
	e.mu.Unlock()
	if n == 0 {
		return ErrNotFound
	}
	e.broadcast()
	return nil
}
