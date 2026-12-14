package spelltimer

import (
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/jasonsoprovich/pq-companion/backend/internal/db"
	"github.com/jasonsoprovich/pq-companion/backend/internal/ws"
)

// Native charm timers.
//
// A charm never logs a land line for its caster: every charm spell's
// cast_on_other is empty, so the spell-landed pipeline can't see one take
// hold. Until now the only charm timer came from the Enchanter trigger pack,
// so a player without the pack had no charm countdown at all (and the pet
// overlay's charm bar sat on "no timer running").
//
// The engine now treats "You begin casting <charm>." as a pending charm and
// starts the timer once the cast time has passed with no resist, interrupt
// or did-not-take-hold line. With a live Zeal pet feed it also waits for a
// pet id to appear, so a charm that failed silently (target too high, already
// have a pet) doesn't start a phantom timer. A pack charm timer started for
// the same cast wins: the native one is skipped rather than duplicated.

// charmConfirmMargin is how long past a charm's cast time the engine waits
// for a resist/interrupt line before taking the charm as landed.
const charmConfirmMargin = 1500 * time.Millisecond

// charmPetWait bounds how much longer, with a live Zeal pet feed, the engine
// waits for the new pet's id before deciding the charm didn't take.
const charmPetWait = 3 * time.Second

// charmPetPoll is the recheck interval while waiting for that pet id.
const charmPetPoll = 500 * time.Millisecond

// pipePetFeedFresh is how recently SetPipePetID must have run for its "no
// pet" to count as evidence (it runs ~10 Hz while the pipe is connected).
const pipePetFeedFresh = 2 * time.Second

// pendingCharm is an in-flight charm cast.
type pendingCharm struct {
	seq      uint64
	spell    *db.Spell
	castAt   time.Time // log time of "You begin casting"
	target   string    // pipe target at cast time ("" without Zeal)
	targetID int
	// petDeadline is set on the first confirm that finds no pet id yet.
	petDeadline time.Time
}

// lookupCharmSpell resolves a cast line's spell name to its DB row when it is
// a charm. The log and quarm.db disagree on backtick vs apostrophe for some
// names ("Boltran`s Agacerie"), so both spellings are tried.
func (e *Engine) lookupCharmSpell(name string) *db.Spell {
	if e.db == nil || name == "" {
		return nil
	}
	names := []string{name}
	if alt := strings.ReplaceAll(name, "`", "'"); alt != name {
		names = append(names, alt)
	} else if alt := strings.ReplaceAll(name, "'", "`"); alt != name {
		names = append(names, alt)
	}
	for _, n := range names {
		spell, err := e.db.GetSpellByExactName(n)
		if err != nil {
			slog.Warn("spelltimer: DB error looking up charm spell", "name", n, "err", err)
			return nil
		}
		if spell != nil {
			if isCharmSpell(spell) {
				return spell
			}
			return nil
		}
	}
	return nil
}

// charmCastRecord is the latest charm cast-begin (log time), cleared when
// any other spell starts casting.
type charmCastRecord struct {
	at       time.Time
	castTime time.Duration
}

// failedCharmWindow is how long after a charm's cast time a resist,
// interrupt or did-not-take-hold line still counts as that cast failing.
// It covers pushback and "You regain your concentration" stretching a cast.
const failedCharmWindow = 10 * time.Second

// recordCharmCast notes a cast-begin: it remembers a charm cast for
// dropFailedCharmTimer and arms the native charm timer.
func (e *Engine) recordCharmCast(castAt time.Time, spellName, target string, targetID int) {
	spell := e.lookupCharmSpell(spellName)
	e.mu.Lock()
	e.charmCast = charmCastRecord{}
	e.charmReplaced = nil
	if spell != nil {
		e.charmCast = charmCastRecord{
			at:       castAt,
			castTime: time.Duration(spell.CastTime) * time.Millisecond,
		}
	}
	e.mu.Unlock()
	if spell != nil {
		e.armCharm(castAt, spell, target, targetID)
	}
}

// dropFailedCharmTimer handles a resist, interrupt or did-not-take-hold line
// that follows a charm cast with no other cast in between. The Enchanter
// pack starts its charm timer on "You begin casting <charm>." (charms log no
// land line), so a cast that never landed left a full-length timer behind on
// the pet overlay and the detrimental timers. Only charm timers started by
// this cast go: a charm already running before it keeps its timer.
func (e *Engine) dropFailedCharmTimer(at time.Time) {
	e.mu.Lock()
	c := e.charmCast
	replaced := e.charmReplaced
	e.charmCast = charmCastRecord{}
	e.charmReplaced = nil
	if c.at.IsZero() || (!at.IsZero() && at.Sub(c.at) > c.castTime+failedCharmWindow) {
		e.mu.Unlock()
		return
	}
	removed := 0
	for k, t := range e.timers {
		if t.IsCharm && !t.CastAt.Before(c.at.Add(-dedupGraceWindow)) {
			delete(e.timers, k)
			removed++
		}
	}
	// Recasting charm on a pet that is still charmed fails ("This NPC
	// cannot be charmed."), but the pack's timer for that cast had already
	// replaced the running one. Put the running one back.
	for _, t := range replaced {
		if _, taken := e.timers[t.ID]; !taken {
			e.timers[t.ID] = t
		}
	}
	if removed == 0 {
		e.mu.Unlock()
		return
	}
	snap := e.snapshot(time.Now())
	e.mu.Unlock()
	slog.Debug("timer-debug: charm cast failed; dropped its timer", "removed", removed)
	e.hub.Broadcast(ws.Event{Type: WSEventTimers, Data: snap})
}

// armCharm records a charm cast and schedules its confirmation. Non-charm
// casts never get here: a charm that landed must not be cancelled by the
// next spell the player starts.
func (e *Engine) armCharm(castAt time.Time, spell *db.Spell, target string, targetID int) {
	if e.trackingMode() == modeTriggersOnly {
		return
	}
	e.mu.Lock()
	e.charmSeq++
	seq := e.charmSeq
	e.pendingCharm = &pendingCharm{
		seq:      seq,
		spell:    spell,
		castAt:   castAt,
		target:   target,
		targetID: targetID,
	}
	e.mu.Unlock()
	delay := time.Duration(spell.CastTime)*time.Millisecond + charmConfirmMargin
	time.AfterFunc(delay, func() { e.confirmCharm(seq) })
}

// confirmCharm starts the timer for pending charm seq unless it was cancelled
// or superseded, or a live pet feed shows no pet arrived.
func (e *Engine) confirmCharm(seq uint64) {
	now := time.Now()
	e.mu.Lock()
	p := e.pendingCharm
	if p == nil || p.seq != seq {
		e.mu.Unlock()
		return
	}
	feedLive := !e.pipePetFeedAt.IsZero() && now.Sub(e.pipePetFeedAt) < pipePetFeedFresh
	if feedLive && e.pipePetID == nil {
		if p.petDeadline.IsZero() {
			p.petDeadline = now.Add(charmPetWait)
		}
		if now.Before(p.petDeadline) {
			e.mu.Unlock()
			time.AfterFunc(charmPetPoll, func() { e.confirmCharm(seq) })
			return
		}
		e.pendingCharm = nil
		e.mu.Unlock()
		slog.Debug("timer-debug: charm cast produced no pet; no timer", "spell", p.spell.Name)
		return
	}
	e.pendingCharm = nil
	// A pack trigger keyed on the same cast line already started a charm
	// timer for this cast.
	for _, t := range e.timers {
		if t.IsCharm && !t.CastAt.Before(p.castAt.Add(-dedupGraceWindow)) {
			e.mu.Unlock()
			return
		}
	}
	e.mu.Unlock()

	spell := p.spell
	landedAt := p.castAt.Add(time.Duration(spell.CastTime) * time.Millisecond)
	ticks := SpellDurationTicks(spell, e.casterLevelFor(spell, true, p.target, landedAt))
	if ticks <= 0 {
		return
	}
	durationSeconds := e.applyDurationModifiers(spell, float64(ticks)*eqTickSeconds)
	caster := e.activePlayerName()

	e.mu.Lock()
	key := timerKey(spell.Name, p.target)
	if p.target != "" && p.targetID != 0 {
		key = timerKey(spell.Name, p.target+targetIDKeySep+strconv.Itoa(p.targetID))
	}
	e.noteCharmReplacedLocked(key)
	e.timers[key] = &ActiveTimer{
		ID:              key,
		SpellName:       spell.Name,
		SpellID:         spell.ID,
		Icon:            spell.NewIcon,
		TargetName:      p.target,
		Category:        categorize(spell),
		CastAt:          landedAt,
		StartsAt:        landedAt,
		ExpiresAt:       landedAt.Add(time.Duration(durationSeconds * float64(time.Second))),
		DurationSeconds: durationSeconds,
		IsCharm:         true,
		CasterCharacter: caster,
	}
	snap := e.snapshot(time.Now())
	e.mu.Unlock()

	slog.Debug("timer-debug: native charm timer started",
		"spell", spell.Name, "target", p.target, "duration_secs", durationSeconds)
	e.hub.Broadcast(ws.Event{Type: WSEventTimers, Data: snap})
}

// noteCharmReplacedLocked remembers the running charm timer at key, if any,
// before a charm timer for the current cast overwrites it.
func (e *Engine) noteCharmReplacedLocked(key string) {
	old := e.timers[key]
	if old == nil || !old.IsCharm || !old.ExpiresAt.After(time.Now()) {
		return
	}
	cp := *old
	e.charmReplaced = append(e.charmReplaced, &cp)
}
