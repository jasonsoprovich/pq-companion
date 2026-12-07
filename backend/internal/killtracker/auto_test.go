package killtracker

import (
	"testing"
	"time"

	"github.com/jasonsoprovich/pq-companion/backend/internal/trigger"
)

func presetRowCount() int {
	n := 0
	for _, p := range Presets() {
		n += len(p.Counters)
	}
	return n
}

// reopen simulates a restart on the same store.
func reopen(t *testing.T, s *Store, settings AutoSettings) *Engine {
	t.Helper()
	e := NewEngine(s, nil)
	e.SetAutoSettings(settings)
	if err := e.ReconcilePresets(); err != nil {
		t.Fatalf("ReconcilePresets: %v", err)
	}
	return e
}

func rowsFor(e *Engine, preset string) []Counter {
	var out []Counter
	for _, c := range e.State().Counters {
		if c.Def.Preset == preset {
			out = append(out, c)
		}
	}
	return out
}

func rowBySlug(t *testing.T, e *Engine, preset, slug string) Counter {
	t.Helper()
	for _, c := range rowsFor(e, preset) {
		if c.Def.PresetCounter == slug && c.Def.Auto {
			return c
		}
	}
	t.Fatalf("no built-in row %s/%s", preset, slug)
	return Counter{}
}

func TestReconcileFreshAndRepeated(t *testing.T) {
	s := openTestStore(t)
	e := reopen(t, s, AutoSettings{})
	if got := len(e.State().Counters); got != presetRowCount() {
		t.Fatalf("fresh install: %d rows, want %d", got, presetRowCount())
	}
	for _, c := range e.State().Counters {
		if !c.Def.Auto || !c.Def.Enabled || c.Def.PresetCounter == "" || !c.EffectiveEnabled {
			t.Fatalf("row %q not an enabled built-in: %+v", c.Def.Name, c.Def)
		}
	}
	for i := 0; i < 3; i++ {
		e = reopen(t, s, AutoSettings{})
	}
	if got := len(e.State().Counters); got != presetRowCount() {
		t.Fatalf("after restarts: %d rows, want %d", got, presetRowCount())
	}
}

func TestReconcileAdoptsLegacyRows(t *testing.T) {
	s := openTestStore(t)
	e := NewEngine(s, nil)
	mud, _ := presetByKey("mudring")
	sr, _ := presetByKey("stonruak")
	legacy := func(def CounterDef) Counter {
		def.PresetCounter = "" // older builds had no identity
		def, err := Validate(def)
		if err != nil {
			t.Fatal(err)
		}
		c, err := e.Create(def)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	// Mudwalkers by name, disabled by the user, with a count.
	walkers := mud.Counters[0]
	walkers.Preset, walkers.Enabled = "mudring", false
	w := legacy(walkers)
	_ = e.SetCount(w.Def.ID, 7)
	// A duplicate legacy Mudwalkers row (an old repeated install).
	dup := mud.Counters[0]
	dup.Preset = "mudring"
	legacy(dup)
	// A renamed Ston`Ruak mob counter: empty pattern, matched by its mobs.
	elders := sr.Counters[1]
	elders.Preset, elders.Name = "stonruak", "My elders"
	legacy(elders)
	// A renamed row whose mobs and pattern match nothing stays hand-made.
	odd := CounterDef{Name: "Renamed odd", Preset: "stonruak", Mobs: []string{"a rat"}, Enabled: true}
	legacy(odd)

	e = reopen(t, s, AutoSettings{})
	got := rowBySlug(t, e, "mudring", "mudwalkers")
	if got.Def.Enabled || got.Count != 7 || got.Def.ID != w.Def.ID {
		t.Fatalf("legacy Mudwalkers not adopted untouched: %+v count=%d", got.Def, got.Count)
	}
	el := rowBySlug(t, e, "stonruak", "elders")
	if el.Def.Name != "My elders" {
		t.Fatalf("renamed Ston`Ruak row not adopted by mobs: %+v", el.Def)
	}
	if g := rowBySlug(t, e, "stonruak", "guards"); g.Def.Name == "My elders" {
		t.Fatal("renamed elders row took the guards identity")
	}
	handMade := 0
	for _, c := range e.State().Counters {
		if !c.Def.Auto {
			handMade++
		}
	}
	if handMade != 2 { // the duplicate and the unmatched row
		t.Fatalf("hand-made rows = %d, want 2", handMade)
	}
	if got := len(e.State().Counters); got != presetRowCount()+2 {
		t.Fatalf("rows = %d, want %d", got, presetRowCount()+2)
	}
}

func TestLegacyFallbackAmbiguousStaysHandMade(t *testing.T) {
	// Two preset counters sharing the same pattern can't be told apart.
	def := CounterDef{Name: "Renamed", Preset: "mudring", Pattern: ""}
	if _, ok := matchLegacyPresetCounter(def); ok {
		t.Fatal("empty pattern and no mobs matched a preset counter")
	}
	p, _ := presetByKey("stonruak")
	both := append(append([]string(nil), p.Counters[0].Mobs...), p.Counters[1].Mobs...)
	if _, ok := matchLegacyPresetCounter(CounterDef{Name: "x", Preset: "stonruak", Mobs: both}); ok {
		t.Fatal("a mob set matching no single counter was adopted")
	}
}

func TestSwitchesNeverWriteRowIntent(t *testing.T) {
	s := openTestStore(t)
	e := reopen(t, s, AutoSettings{})
	// Partly-enabled preset: the user turned one Mud Ring row off.
	g := rowBySlug(t, e, "mudring", "gorgers")
	if err := e.SetEnabled(g.Def.ID, false); err != nil {
		t.Fatal(err)
	}
	check := func(stage string, wantEffective bool) {
		t.Helper()
		for _, c := range rowsFor(e, "mudring") {
			wantEnabled := c.Def.PresetCounter != "gorgers"
			if c.Def.Enabled != wantEnabled {
				t.Fatalf("%s: %s Enabled=%v, want %v", stage, c.Def.PresetCounter, c.Def.Enabled, wantEnabled)
			}
			if c.EffectiveEnabled != (wantEnabled && wantEffective) {
				t.Fatalf("%s: %s effective=%v", stage, c.Def.PresetCounter, c.EffectiveEnabled)
			}
		}
	}
	check("on", true)
	e.SetAutoSettings(AutoSettings{Off: true})
	check("master off", false)
	// An unrelated config update while off re-applies the same switches.
	e.SetAutoSettings(AutoSettings{Off: true})
	check("config update while off", false)
	e = reopen(t, s, AutoSettings{Off: true})
	check("restart while off", false)
	e.SetAutoSettings(AutoSettings{})
	check("master on", true)
	e.SetAutoSettings(AutoSettings{DisabledPresets: []string{"mudring"}})
	check("preset off", false)
	e.SetAutoSettings(AutoSettings{})
	check("preset on", true)
	if err := e.EnablePreset("mudring"); err != nil {
		t.Fatal(err)
	}
	if !rowBySlug(t, e, "mudring", "gorgers").Def.Enabled {
		t.Fatal("Enable all rows left a row off")
	}
}

func TestSwitchedOffPresetDoesNotCount(t *testing.T) {
	e := NewEngine(nil, nil)
	e.now = func() time.Time { return t0 }
	if err := e.ReconcilePresets(); err != nil {
		t.Fatal(err)
	}
	e.SetZone("Plane of Earth")
	e.SetAutoSettings(AutoSettings{DisabledPresets: []string{"mudring"}})
	kill := func() {
		e.countKill(t0, "an earthen mudwalker")
	}
	kill()
	if c := rowBySlug(t, e, "mudring", "mudwalkers"); c.Count != 0 {
		t.Fatalf("switched-off preset counted: %d", c.Count)
	}
	e.SetAutoSettings(AutoSettings{})
	kill()
	if c := rowBySlug(t, e, "mudring", "mudwalkers"); c.Count != 1 {
		t.Fatalf("count after switching on = %d, want 1", c.Count)
	}
}

func TestRenameThenRestartNoDuplicate(t *testing.T) {
	s := openTestStore(t)
	e := reopen(t, s, AutoSettings{})
	row := rowBySlug(t, e, "mudring", "mudwalkers")
	def := row.Def
	def.Name = "Walkers (mine)"
	def.PresetCounter, def.Auto, def.Preset = "", false, "" // what the editor sends
	if _, err := e.Update(def); err != nil {
		t.Fatal(err)
	}
	e.SetAutoSettings(AutoSettings{Off: true}) // unrelated config update
	e = reopen(t, s, AutoSettings{})
	rows := rowsFor(e, "mudring")
	if len(rows) != 3 {
		t.Fatalf("Mud Ring rows after rename+restart = %d, want 3", len(rows))
	}
	if got := rowBySlug(t, e, "mudring", "mudwalkers"); got.Def.Name != "Walkers (mine)" {
		t.Fatalf("rename lost: %q", got.Def.Name)
	}
	if err := e.Delete(row.Def.ID); err != ErrBuiltIn {
		t.Fatalf("deleting a built-in row: err=%v, want ErrBuiltIn", err)
	}
}

func TestActiveFlag(t *testing.T) {
	s := openTestStore(t)
	e := reopen(t, s, AutoSettings{})
	now := t0
	e.now = func() time.Time { return now }
	e.SetZone("Plane of Earth")
	walkers := rowBySlug(t, e, "mudring", "mudwalkers")
	active := func() bool {
		t.Helper()
		return rowBySlug(t, e, "mudring", "mudwalkers").Active
	}
	if active() {
		t.Fatal("idle event active")
	}
	e.countKill(now, "an earthen mudwalker")
	if active() {
		t.Fatal("a single stray kill made the event active")
	}
	e.countKill(now, "an earthen mudwalker")
	if !active() {
		t.Fatal("two kills did not make the event active")
	}
	e.SetZone("Plane of Knowledge")
	if active() {
		t.Fatal("event active outside its zone")
	}
	e.SetZone("Plane of Earth")
	now = t0.Add(activeStaleAfter + time.Second)
	if active() {
		t.Fatal("event still active after going stale")
	}
	// A live clock keeps it active with no kills; expiry ends it.
	_ = e.SetCount(walkers.Def.ID, 0)
	e.mu.Lock()
	for _, c := range e.counters {
		if c.Def.ID == walkers.Def.ID {
			c.ClockStartedAt = now.Unix()
			e.persistLocked(c)
		}
	}
	e.mu.Unlock()
	if !active() {
		t.Fatal("live clock not active")
	}
	// A persisted clock that ran out while the app was closed.
	e = reopen(t, s, AutoSettings{})
	end := now.Add(time.Duration(earthRingSecs+1) * time.Second)
	e.now = func() time.Time { return end }
	e.SetZone("Plane of Earth")
	if rowBySlug(t, e, "mudring", "mudwalkers").Active {
		t.Fatal("expired persisted clock still active")
	}
	// Hand-made counters show whenever they're on and in zone.
	c, err := e.Create(CounterDef{Name: "Mine", Mobs: []string{"a rat"}, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range e.State().Counters {
		if x.Def.ID == c.Def.ID && !x.Active {
			t.Fatal("hand-made counter not active")
		}
	}
}

func TestZoneChangeAndTickBroadcast(t *testing.T) {
	hub := &fakeHub{}
	e := NewEngine(nil, hub)
	now := t0
	e.now = func() time.Time { return now }
	if err := e.ReconcilePresets(); err != nil {
		t.Fatal(err)
	}
	e.SetZone("Plane of Earth")
	e.countKill(now, "an earthen mudwalker")
	e.countKill(now, "an earthen mudwalker")
	_ = e.State() // a client read: the active set is now known

	n := len(hub.events)
	e.SetZone("Plane of Earth") // same zone: nothing new
	if len(hub.events) != n {
		t.Fatal("same-zone SetZone broadcast")
	}
	e.SetZone("Plane of Knowledge")
	if len(hub.events) != n+1 {
		t.Fatal("zone change did not broadcast")
	}
	e.SetZone("Plane of Earth")
	n = len(hub.events)
	e.tick()
	if len(hub.events) != n {
		t.Fatal("tick broadcast with nothing changed")
	}
	now = t0.Add(activeStaleAfter + time.Second)
	e.tick()
	if len(hub.events) != n+1 {
		t.Fatal("tick did not broadcast when the event went stale")
	}
	e.tick()
	if len(hub.events) != n+1 {
		t.Fatal("tick broadcast twice for one change")
	}
}

// Built-in counters follow the alert mode; hand-made ones always alert.
func TestBuiltInAlertMode(t *testing.T) {
	built := &Counter{Def: CounterDef{ID: "b", Name: "Ring", Auto: true, AlertOverlay: true}}
	mine := &Counter{Def: CounterDef{ID: "m", Name: "Mine", AlertOverlay: true}}
	for _, tt := range []struct {
		mode         string
		wantBuilt    bool
		wantRequires string
	}{
		{AlertModeOverlay, true, "killCounter"},
		{AlertModeAlways, true, ""},
		{AlertModeOff, false, ""},
		{"bogus", true, "killCounter"},
	} {
		hub := &fakeHub{}
		e := NewEngine(nil, hub)
		e.SetAutoSettings(AutoSettings{AlertMode: tt.mode})
		hub.events = nil
		e.fire([]alert{{counter: built, text: "ring"}, {counter: mine, text: "mine"}})
		got := map[string]trigger.TriggerFired{}
		for _, ev := range hub.events {
			if f, ok := ev.Data.(trigger.TriggerFired); ok {
				got[f.MatchedLine] = f
			}
		}
		if m, ok := got["mine"]; !ok || m.RequiresOverlay != "" {
			t.Errorf("mode %q: hand-made alert = %+v, %v", tt.mode, m, ok)
		}
		b, ok := got["ring"]
		if ok != tt.wantBuilt || b.RequiresOverlay != tt.wantRequires {
			t.Errorf("mode %q: built-in alert = %+v, %v", tt.mode, b, ok)
		}
	}
}
