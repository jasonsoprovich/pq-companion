package spelltimer

import (
	"testing"
	"time"

	"github.com/jasonsoprovich/pq-companion/backend/internal/db"
	"github.com/jasonsoprovich/pq-companion/backend/internal/logparser"
	"github.com/jasonsoprovich/pq-companion/backend/internal/ws"
)

// Real spells_new class columns (0-indexed into db.Spell.ClassLevels).
const (
	clericClassLevelsIdx       = 1
	shadowKnightClassLevelsIdx = 4
)

// selfLandEngine builds a DB-backed engine for "Batt" with the given scope,
// class filter (classIdx < 0 = off) and "Only show spells I cast" setting.
func selfLandEngine(t *testing.T, scope string, classIdx int, onlyMine bool) *Engine {
	t.Helper()
	database, err := db.Open("../../data/quarm.db")
	if err != nil {
		t.Skipf("quarm.db not available: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	charCtx := func() (string, string, int) { return "/eq", "Batt", -1 }
	e := NewEngine(ws.NewHub(), database, charCtx,
		func() string { return scope },
		func() (bool, int) { return classIdx >= 0, classIdx },
		nil, nil, nil, nil)
	e.SetOnlyMyCastsProvider(func() bool { return onlyMine })
	return e
}

func castLocally(e *Engine, spell string) {
	e.mu.Lock()
	e.lastCastSpell = spell
	e.lastCastAt = time.Now()
	e.mu.Unlock()
}

func landOnMe(e *Engine, spell string) bool {
	e.onSpellLanded(time.Now(), logparser.SpellLandedData{
		Kind:      logparser.SpellLandedKindYou,
		SpellName: spell,
	})
	_, ok := e.timers[timerKey(spell, "Batt")]
	return ok
}

// A shadow knight groupmate's Aura of Darkness lands its recourse on the
// whole group. No class can cast the recourse itself, so it used to pass the
// class filter as if it were the player's own item clicky.
func TestSelfLand_OthersRecourseDroppedByClassFilter(t *testing.T) {
	e := selfLandEngine(t, scopeCastByMe, clericClassLevelsIdx, false)
	if landOnMe(e, "Aura of Darkness Recourse") {
		t.Error("cleric with class filter should not track a groupmate's Aura of Darkness Recourse")
	}
}

// Without the class filter, cast_by_me still keeps every buff on the player,
// a groupmate's recourse included: unchanged default behaviour.
func TestSelfLand_OthersRecourseKeptWithoutFilters(t *testing.T) {
	e := selfLandEngine(t, scopeCastByMe, -1, false)
	if !landOnMe(e, "Aura of Darkness Recourse") {
		t.Error("cast_by_me without filters should keep buffs landing on the player")
	}
}

// The shadow knight's own recourse is theirs: it follows their own cast of
// the parent spell, so the class filter keeps it.
func TestSelfLand_OwnRecourseKeptByClassFilter(t *testing.T) {
	e := selfLandEngine(t, scopeCastByMe, shadowKnightClassLevelsIdx, true)
	castLocally(e, "Aura of Darkness")
	if !landOnMe(e, "Aura of Darkness Recourse") {
		t.Error("the caster's own recourse should be tracked under class filter + only my casts")
	}
}

// Real item clickies (no class can cast them, no recourse parent) keep the
// existing exemption: landing on the player still counts as the player's.
func TestSelfLand_ItemClickyStillExempt(t *testing.T) {
	e := selfLandEngine(t, scopeCastByMe, clericClassLevelsIdx, false)
	if !landOnMe(e, "Shield of the Eighth") {
		t.Error("an item clicky landing on the player should still pass the class filter")
	}
}

// "Only show spells I cast" drops a buff another player cast on you and
// keeps your own.
func TestSelfLand_OnlyMyCasts(t *testing.T) {
	e := selfLandEngine(t, scopeCastByMe, -1, true)
	if landOnMe(e, "Symbol of Transal") {
		t.Error("only my casts: another cleric's Symbol on me should be dropped")
	}
	castLocally(e, "Symbol of Transal")
	if !landOnMe(e, "Symbol of Transal") {
		t.Error("only my casts: my own Symbol on me should be tracked")
	}
}

func TestSelfLand_OnlyMyCastsAppliesToSelfScope(t *testing.T) {
	e := selfLandEngine(t, scopeSelf, -1, true)
	if landOnMe(e, "Symbol of Transal") {
		t.Error("only my casts should apply under self scope too")
	}
}

func TestSelfLand_OnlyMyCastsIgnoredUnderAnyone(t *testing.T) {
	e := selfLandEngine(t, scopeAnyone, -1, true)
	if !landOnMe(e, "Symbol of Transal") {
		t.Error("only my casts is ignored under anyone scope")
	}
}

// With the Zeal pipe, the spell action's source decides, ahead of the log
// timing heuristics.
func TestSelfLandIsMine_PipeSource(t *testing.T) {
	e := selfLandEngine(t, scopeCastByMe, -1, true)
	spell, err := e.db.GetSpellByExactName("Symbol of Transal")
	if err != nil || spell == nil {
		t.Fatalf("lookup: %v", err)
	}
	e.mu.Lock()
	e.selfSpawnID = 100
	e.mu.Unlock()
	castLocally(e, "Symbol of Transal")
	if e.selfLandIsMine(landCorrelation{sourceID: 200}, spell.Name, spell) {
		t.Error("pipe source of another spawn should win over a matching local cast")
	}
	if !e.selfLandIsMine(landCorrelation{sourceID: 100}, spell.Name, spell) {
		t.Error("pipe source of the player should count as mine")
	}
}

// An NPC casting a detrimental on the player isn't the player's cast, even
// when the player just cast the same spell on that NPC.
func TestSelfLand_OnlyMyCastsDropsNPCDetrimental(t *testing.T) {
	e := selfLandEngine(t, scopeCastByMe, -1, true)
	castLocally(e, "Pyrocruor")
	e.lastCastTarget = "a ghoulish revenant"
	if landOnMe(e, "Pyrocruor") {
		t.Error("an NPC's Pyrocruor on the player should be dropped")
	}

	off := selfLandEngine(t, scopeCastByMe, -1, false)
	if !landOnMe(off, "Pyrocruor") {
		t.Error("without the setting, detrimentals on the player stay")
	}
}

const bondOfDeathID = 456

func bondOnMe(seq uint64) logparser.LogEvent {
	return landEvent(seq, logparser.SpellLandedData{
		Kind: logparser.SpellLandedKindYou,
		Candidates: []logparser.SpellLandedCandidate{
			{SpellID: bondOfDeathID, SpellName: "Bond of Death"},
			{SpellID: 1816, SpellName: "Soul Well"},
		},
	})
}

func startBond(e *Engine, target string) {
	e.StartExternal("Bond of Death", "dot", 54, 0, time.Now(), nil, bondOfDeathID, target, "", false, "", false)
}

// The Necromancer pack's Bond of Death trigger matches "You feel your life
// force drain away." and is handed the combat target. The row must not claim
// the player's DoT is on the mob that cast it.
func TestTriggerOnSelfLand_NotBoundToCombatTarget(t *testing.T) {
	const mob = "a ghoulish revenant"
	for _, onlyMine := range []bool{true, false} {
		e := selfLandEngine(t, scopeCastByMe, -1, onlyMine)
		e.PrimeLands([]logparser.LogEvent{bondOnMe(1)})
		e.SetLineSeq(1)
		startBond(e, mob)
		_, onMe := e.timers[timerKey("Bond of Death", "Batt")]
		if onMe == onlyMine || len(e.timers) > 1 || (onlyMine && len(e.timers) != 0) {
			t.Errorf("onlyMine=%v: timers = %v", onlyMine, keysOf(e.timers))
		}
		e.EndBatch()

		// Any other line (the player's own Bond landing on the mob) is untouched.
		e.ClearAll()
		startBond(e, mob)
		if _, ok := e.timers[timerKey("Bond of Death", mob)]; !ok {
			t.Errorf("onlyMine=%v: own cast on the mob missing: %v", onlyMine, keysOf(e.timers))
		}
	}
}

// "The bond fades." prints when the DoT leaves the player, so it must not end
// the player's own Bond of Death on a mob.
func TestStopExternalOnLine_SelfFadeKeepsMobTimer(t *testing.T) {
	e := selfLandEngine(t, scopeCastByMe, -1, false)
	add := func(target string) {
		key := timerKey("Bond of Death", target)
		e.timers[key] = &ActiveTimer{ID: key, SpellName: "Bond of Death", SpellID: bondOfDeathID,
			TargetName: target, Category: CategoryDot, ExpiresAt: time.Now().Add(time.Minute)}
	}
	add("a ghoulish revenant")
	add("Batt")
	e.StopExternalOnLine("Bond of Death", bondOfDeathID, "The bond fades.")
	if _, ok := e.timers[timerKey("Bond of Death", "a ghoulish revenant")]; !ok || len(e.timers) != 1 {
		t.Errorf("want only the mob's timer left, got %v", keysOf(e.timers))
	}
	e.StopExternalOnLine("Bond of Death", bondOfDeathID, "Your target resisted the Bond of Death spell.")
	if len(e.timers) != 0 {
		t.Errorf("other worn-off lines still clear the timer, got %v", keysOf(e.timers))
	}
}
