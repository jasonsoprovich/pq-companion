package spelltimer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jasonsoprovich/pq-companion/backend/internal/buffmod"
	"github.com/jasonsoprovich/pq-companion/backend/internal/db"
	"github.com/jasonsoprovich/pq-companion/backend/internal/logparser"
	"github.com/jasonsoprovich/pq-companion/backend/internal/ws"
)

// CharacterContext supplies the active character + EQ install path + 0-indexed
// EQ class so the engine can resolve item/AA duration focuses for a cast.
// Returning empty strings disables modifier resolution (timers fall back to
// base duration). Returning a class of -1 means "class unknown" — bard-specific
// rules in buffmod.Resolve are then skipped.
type CharacterContext func() (eqPath, charName string, class int)

// ScopeProvider returns the user-configured tracking scope ("self",
// "cast_by_me", or "anyone"). The engine calls this on every landed event so
// a config change takes effect immediately without restarting the engine.
// Empty / unknown values are treated as "cast_by_me" to match the current
// default behaviour.
type ScopeProvider func() string

// ClassFilterProvider returns whether to additionally filter buff timers by
// class castability, plus the active character's class index (0–14). When
// enabled is true and classIndex is in range, the engine drops buff-category
// timers whose source spell isn't castable by the player's class — so a
// paladin's Spiritual Purity or a shaman's Talisman of the Brute landing on
// an enchanter no longer clutter the enchanter's overlay.
//
// Returning enabled=false (or a nil provider) disables the filter; that's the
// default for backwards compatibility.
type ClassFilterProvider func() (enabled bool, classIndex int)

// ModeProvider returns the user-configured tracking mode ("auto" or
// "triggers_only"). In "triggers_only" the spell-landed pipeline still
// parses log lines (so cast disambiguation keeps working for any triggers
// that key off SpellID) but does NOT create timer rows itself — only
// triggers/packs do. nil provider or empty/unknown string means "auto".
type ModeProvider func() string

// OwnedItemsProvider returns the item IDs the active character currently owns
// (equipped + bags), from the most recent Zeal inventory export. Used to break
// ties when several item clickies share identical land text ("Your eyes
// tingle." is produced by Acumen, Ultravision, See Invisible, Serpent Sight
// and Chill Sight clickies) and there's no "begin casting" line to
// disambiguate: the one the player actually carries is the spell that landed.
// nil provider or empty slice means "inventory unknown" — no narrowing.
type OwnedItemsProvider func() []int

// KeepExpiredProvider returns whether expired buff/detrimental timers should
// linger in the overlay (as overdue count-ups) instead of being dropped on
// expiry or worn-off. The engine calls this live so a Settings change takes
// effect without a restart. nil provider or false means the default: remove a
// timer the moment it expires.
type KeepExpiredProvider func() bool

// ExpiredKeepProvider returns how long an expired timer for spellName should
// linger as an overdue row before being dropped, when keep-expired is on —
// the user's Buff/Detrimental caps and per-spell overrides. detrimental is
// true for every non-buff category. Called live from pruneExpired so a
// Settings change applies to rows already lingering.
type ExpiredKeepProvider func(spellName string, detrimental bool) time.Duration

// CHChainMissProvider reports whether CH-chain possible-miss flagging should
// run — mirrors chchain.CastWatcher's own gate (config.CHChainSettings
// Enabled && PossibleMissEnabled). Without this the engine has no visibility
// into that setting: with the cast watcher disabled, ConfirmCast is never
// called, so pruneExpired would flag every single CH-chain timer a possible
// miss regardless of what the user configured. nil provider or true means
// flagging runs (the default, matching the setting's own default-on).
type CHChainMissProvider func() bool

const (
	scopeSelf     = "self"
	scopeCastByMe = "cast_by_me"
	scopeAnyone   = "anyone"
)

const (
	modeAuto         = "auto"
	modeTriggersOnly = "triggers_only"
)

// classCannotCast is the sentinel value spells_new uses in classes1–classes15
// for "this class can never cast this spell at any level". Anything else
// (1–60 in the classic ruleset) is a valid level requirement.
const classCannotCast = 255

// targetTypeSelf is the spells_new.targettype value for a self-only spell
// under the EQMacEmu/Server SpellTargetType enum (ST_Self = 6). Used to
// recognise item-clicky self-buffs whose underlying spell is not castable
// by any class (e.g. Shield of the Eighth from the Coldain Insignia Ring).
const targetTypeSelf = 6

// isItemClicky returns true when no player class can cast the underlying
// spell — i.e. classes1..classes15 are all the cannot-cast sentinel. These
// are typically item-click effects, AA-triggered spells, or NPC-only spells
// that reached the player via a worn/clicky item. Used to bypass the
// class-castability filter on the buff path and to correct goodEffect
// mis-flagging in the categoriser.
func isItemClicky(spell *db.Spell) bool {
	for _, lvl := range spell.ClassLevels {
		if lvl < classCannotCast {
			return false
		}
	}
	return true
}

// classFilterAllowsSpell reports whether a landed buff or detrimental
// survives the optional "only show spells my class can cast" filter. Used
// for both categories: a raid enchanter with scope=anyone wants other
// enchanters' buffs (VoG, etc.) AND their mez/tash landing on any target,
// without being flooded by shaman/cleric buffs or non-enchanter debuffs.
//
// Spells no player class can cast (isItemClicky == true) cover three very
// different cases that the spell data can't tell apart: item clickies the
// user triggered, OTHER players' item clickies, and NPC-only buffs/recourses
// (e.g. Fiery Might, Harmonize, Shroud of Pain Recourse — all target-self,
// all classes 255). Two signals distinguish "mine" from "someone else's":
// the spell landed on the active player (a self clicky), or it matches the
// player's own recent "You begin casting" line (a targeted clicky such as the
// enchanter epic's Speed of the Shissar cast on a pet or groupmate — see
// recentSelfCastMatches). mine carries either. Without that gate,
// scope=anyone surfaces every clicky and NPC self-buff cast by anyone in the
// zone, flooding the overlay with spells the user's class can't cast.
func classFilterAllowsSpell(spell *db.Spell, mine, enabled bool, classIdx int) bool {
	if !enabled {
		return true
	}
	if isItemClicky(spell) && mine {
		return true
	}
	if classIdx < 0 || classIdx >= len(spell.ClassLevels) {
		// Unknown / unset class — don't filter rather than hide everything.
		return true
	}
	return spell.ClassLevels[classIdx] < classCannotCast
}

// broadcastInterval is how often the engine pushes timer state updates to
// WebSocket clients while timers are active.
const broadcastInterval = time.Second

// dedupGraceWindow is the time after a timer is created during which a second
// create attempt for the same spell name (across any target) is treated as a
// redundant duplicate. This catches the case where both the spell-landed
// pipeline and a user-defined custom trigger fire for the same buff —
// whichever wins first gets to define the timer; the other is suppressed.
const dedupGraceWindow = 3 * time.Second

// lastCastWindow is the time after EventSpellCast within which a
// landed/disambiguation/did-not-take-hold message is still considered to
// refer to that cast. EQ's land messages typically follow the cast within
// a second; this allows for slow casts plus modest log latency.
const lastCastWindow = 30 * time.Second

// timerKeySep separates the spell name from the target name in a timer's
// composite key. Picked so a literal '@' never appears in either side.
const timerKeySep = "@"

// deferredRenderSpells are spells whose trigger-driven cast-begin entry
// should NOT render a timer immediately. Instead the trigger metadata
// (threshold, alerts) is stashed as a pendingArm and grafted onto the
// real timer when the spell-landed pipeline fires. This eliminates the
// brief "ghost" timer the user saw on every mez cast and avoids leaving
// a stale full-duration timer on fizzle/interrupt/push.
//
// Scope: only the three mez spells whose shared land text ("X has been
// mesmerized.") forces the trigger pack to fire on cast-begin in the
// first place. Charm/Root/Fetter cast-begin triggers stay synchronous —
// the spell-landed pipeline is unreliable for charm (empty cast_on_other)
// and the user hasn't reported the same visual artifact for those lines.
var deferredRenderSpells = map[string]bool{
	"Mesmerize":     true,
	"Mesmerization": true,
	"Dazzle":        true,
}

// pendingArmTTL is how long a pendingArm survives without a matching
// spell-landed event. Covers the longest deferred cast time (Dazzle = 2s)
// plus a generous interrupt window before we give up and assume the cast
// fizzled / was pushed / never lands. Lazy-GC'd on every StartExternal.
const pendingArmTTL = 10 * time.Second

// pendingArm holds trigger-supplied metadata for a deferred-render spell
// while we wait for the spell-landed event to materialise the real timer.
// See deferredRenderSpells.
type pendingArm struct {
	DisplayThresholdSecs float64
	TimerAlerts          json.RawMessage
	BarColor             string
	Pinned               bool
	CustomGroup          string
	ArmedAt              time.Time
}

// timerKey returns the composite map key used to identify a timer. Targets
// that aren't tied to a specific recipient (e.g. trigger-driven timers) pass
// an empty string — the resulting key still namespaces them away from any
// spell-derived timer with the same spell name.
func timerKey(spellName, targetName string) string {
	return spellName + timerKeySep + targetName
}

// stackKeySep separates a stacking timer's base key from its per-firing
// counter suffix. Distinct from timerKeySep so the two never collide.
const stackKeySep = "#"

// targetIDKeySep separates a captured target name from the disambiguating
// spawn-id suffix keyTargetTokenLocked appends. Distinct from timerKeySep
// and stackKeySep so none of the three can ever collide with each other or
// with a legitimate mob name (EQ names can't contain "#" or "@").
const targetIDKeySep = "#id:"

// castSelfSlowWindow bounds how long a "You begin casting <spell>." cast-
// start observation (lastCastSpell/lastCastAt/lastCastTargetID) stays
// eligible to disambiguate that same spell's later trigger-driven landed
// firing by spawn id — see keyTargetTokenLocked. Generous relative to
// these spells' actual cast times (a few seconds) while short enough that
// it can't bleed into a later, unrelated recast of the same spell on a
// different mob.
const castSelfSlowWindow = 10 * time.Second

// pipeTargetSettle is how long the Zeal pipe's reported target NAME
// (HandlePipeTarget, from a MsgLabel envelope) and target ID
// (SetPipeTargetID, from a separate per-tick MsgPlayer envelope) must each
// have held their current value before settledPipeTargetIDLocked trusts
// them as describing the same mob. The two arrive as independent pipe
// messages with no guaranteed pairing, so a corpse name can transiently
// land a tick ahead of (or behind) the id update — pairing a fresh corpse
// name with the PREVIOUS target's id, which may belong to a different,
// still-alive same-named mob. Comfortably longer than one pipe tick
// (~100ms) so a pair that arrived a tick apart has time to catch up, short
// enough to feel instant to the player.
const pipeTargetSettle = 300 * time.Millisecond

// killEvidenceGrace is how long removeOnKill's ambiguous-kill queue
// (pendingKills — see its doc comment) waits for exact spawn-id evidence
// to resolve a same-named kill before resolvePendingKillsLocked flags the
// still-untouched instances MaybeDead instead of leaving them silently
// unmarked.
const killEvidenceGrace = 2 * time.Second

// aliveGraceBeforeKill is slack resolvePendingKillsLocked gives an "alive"
// observation (aliveSeenIDs) that landed slightly BEFORE a pendingKill was
// recorded — the ~250ms log poll cadence means "I saw it alive" and "it
// died" can be reported within the same window without the sighting
// actually being stale evidence.
const aliveGraceBeforeKill = 1 * time.Second

// pendingKill is an ambiguous EventKill / corpse-target observation that
// removeOnKill couldn't tie to an exact spawn id — a kill credited to
// someone other than the active character, or a corpse/self-kill whose
// target name and id hadn't settled together yet (see removeOnKill's doc
// comment). Queued for resolvePendingKillsLocked to settle once
// killEvidenceGrace has passed with no exact-id removal superseding it.
type pendingKill struct {
	name string // normalizeNPCName(target)
	at   time.Time
}

// pipeDeath is one Zeal pipe death event, kept for pipeDeathWindow — see
// Engine.pipeDeaths.
type pipeDeath struct {
	name string // normalizeNPCName(name)
	at   time.Time
}

// deadIDTTL is how long a pipe-reported death keeps a spawn id marked dead.
// Far longer than any log lag, far shorter than a respawn reusing the id.
const deadIDTTL = 60 * time.Second

// pipeCastStart is a cast as the pipe first reported it, with the target
// selected at that moment. See Engine.pipeCastStart.
type pipeCastStart struct {
	spell  string
	target string
	id     int
	at     time.Time
}

// pipeCastStartWindow is how long after the pipe first shows a cast the
// log's matching "You begin casting" line may arrive and still use the
// pipe's target snapshot.
const pipeCastStartWindow = 5 * time.Second

// pipeDeathWindow is how far apart a pipe death event and a log kill line
// for the same death may land. The pipe normally wins (Zeal forwards the
// packet before the client prints the chat line, which the tailer then
// polls), but a lagging pipe tick can reorder them.
const pipeDeathWindow = 3 * time.Second

// keyTargetTokenLocked returns targetName as-is, or targetName with a
// disambiguating "#id:<spawnid>" suffix appended, when this StartExternal
// call can be confidently attributed to the active character's own very
// recent cast of spell landing on their live-selected target. Callers must
// hold e.mu.
//
// This only ever affects the internal timer map key — via timerKey — so
// two identically-named mobs the player personally slowed in quick
// succession get independent rows instead of colliding on name (reported
// by Grimrose/SoS against the built-in Slows pack: two same-named mobs
// slowed at once showed only one countdown). It never changes the
// displayed TargetName, which stays the plain mob name.
//
// Deliberately narrow — requires all of:
//   - the trigger captured a target name at all (targetName != "");
//   - Zeal reported a live target spawn id at the moment of the player's
//     most recent spell cast (lastCastTargetID != 0);
//   - that cast's spell name matches this landed spell's name exactly
//     (case-insensitively);
//   - it happened within castSelfSlowWindow of this firing;
//   - the spell is a single-target type (isSingleTargetSpellType) — a
//     group/AE spell lands on several recipients from one cast, so the
//     caster's single live-selected target at cast time can't identify any
//     one of them; tagging every land with the same id would just make
//     them all collide on THAT id instead of on the plain name; and
//   - when the pipe also recorded WHO the player had targeted at cast time
//     (lastCastTarget — the name snapshot recentSelfCastMatches also
//     consults), it agrees with the mob this instance actually landed on.
//
// Outside that rule, a detrimental on a named mob the player has targeted
// is still tagged with the target's id (namedTargetTokenLocked). Otherwise
// targetName passes through unchanged for a slow cast by someone else in
// the raid (no cast-start line for another player's cast reaches this
// client), an NPC-cast slow (no cast-start line at all), a group/AE spell,
// or once the window lapses. Those cases keep colliding on name as before
// for generic "a/an/the …" mobs: the
// underlying limitation is that EQ's log carries no spawn id on the
// landed-effect line itself, documented in LIMITATIONS.md §1.3.
//
// Called from both StartExternal (trigger-driven timers) and onSpellLanded
// (the default auto-tracking pipeline) — the latter is what makes slow
// tracking under the default "auto" mode benefit from this at all; before
// that wiring, only trigger-driven timers (e.g. the built-in Slows pack)
// ever got tagged, so an auto-mode user never saw the disambiguation.
func (e *Engine) keyTargetTokenLocked(spell *db.Spell, targetName string, at time.Time) string {
	if targetName == "" || spell == nil || spell.Name == "" {
		return targetName
	}
	// Beneficial spells land on players/pets, whose names are already unique,
	// so there is nothing to disambiguate. Tagging them only splits one buff
	// into two rows (tagged when the cast is correlated with a pipe target id,
	// untagged when it isn't — another caster's cast, a missing id, or a new
	// spawn id after zoning), and the old row then runs out beside the refresh.
	if spell.GoodEffect != 0 {
		return targetName
	}
	if e.lastCastTargetID == 0 || e.lastCastSpell == "" ||
		!strings.EqualFold(e.lastCastSpell, spell.Name) {
		return e.namedTargetTokenLocked(targetName)
	}
	// Both log timestamps: a land in the cast's own second is d == 0.
	if d := at.Truncate(time.Second).Sub(e.lastCastLogAt.Truncate(time.Second)); d < 0 || d > castSelfSlowWindow {
		return e.namedTargetTokenLocked(targetName)
	}
	if !isSingleTargetSpellType(spell.TargetType) {
		return e.namedTargetTokenLocked(targetName)
	}
	if e.lastCastTarget != "" && normalizeNPCName(e.lastCastTarget) != normalizeNPCName(targetName) {
		return e.namedTargetTokenLocked(targetName)
	}
	return targetName + targetIDKeySep + strconv.Itoa(e.lastCastTargetID)
}

// namedTargetTokenLocked tags a detrimental that isn't the player's own
// recent cast (another player's, or one keyTargetTokenLocked couldn't tie to
// a cast) with the player's current target's spawn id, but only when the
// target is a named mob of the same name and the pipe's name and id have
// settled. A named mob has one live spawn at a time, so the id is safe.
// Generic "a/an/the …" mobs are never tagged this way: the observer's
// target is just one of several same-named spawns, and a wrong id is worse
// than none. Caller must hold e.mu.
func (e *Engine) namedTargetTokenLocked(targetName string) string {
	if isGenericNPCName(targetName) ||
		normalizeNPCName(e.lastPipeTarget) != normalizeNPCName(targetName) {
		return targetName
	}
	id := e.settledPipeTargetIDLocked(time.Now())
	if id == 0 {
		return targetName
	}
	return targetName + targetIDKeySep + strconv.Itoa(id)
}

// isGenericNPCName reports whether name is a generic spawn name ("a gnoll",
// "an orc pawn", "the ghost of …") rather than a named mob.
func isGenericNPCName(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	return n == "" || strings.HasPrefix(n, "a ") || strings.HasPrefix(n, "an ") ||
		strings.HasPrefix(n, "the ")
}

// parseKeyTargetID extracts the disambiguating spawn-id suffix a timer's
// composite key carries (see keyTargetTokenLocked), or 0 if the key has none
// — either because it predates the disambiguation feature or because
// keyTargetTokenLocked couldn't confidently attribute it to a self-cast.
func parseKeyTargetID(key string) int {
	idx := strings.LastIndex(key, targetIDKeySep)
	if idx < 0 {
		return 0
	}
	id, err := strconv.Atoi(key[idx+len(targetIDKeySep):])
	if err != nil {
		return 0
	}
	return id
}

// maxStackedPerName caps how many stacked rows a single trigger (by
// SpellName) can have active at once. Guards against a misconfigured
// trigger on a common log line spawning runaway timer counts — both for the
// user's overlay (unbounded rows) and snapshot()'s O(n²) sort, which runs
// every broadcastInterval.
const maxStackedPerName = 20

// evictOldestStackedLocked drops the soonest-to-expire stacked timer for
// name once maxStackedPerName is reached, making room for the new one about
// to be inserted. Must be called with e.mu held. No-op under the cap.
func (e *Engine) evictOldestStackedLocked(name string) {
	var oldestKey string
	var oldestExpiry time.Time
	count := 0
	for k, t := range e.timers {
		if !t.Stacked || t.SpellName != name {
			continue
		}
		count++
		if oldestKey == "" || t.ExpiresAt.Before(oldestExpiry) {
			oldestKey, oldestExpiry = k, t.ExpiresAt
		}
	}
	if count < maxStackedPerName || oldestKey == "" {
		return
	}
	delete(e.timers, oldestKey)
	slog.Warn("timer-debug: stacked timer cap reached, evicted oldest",
		"name", name, "cap", maxStackedPerName)
}

// sameSpellForDedup reports whether an existing timer represents the same
// underlying spell as an incoming (name, spellID) pair, for cross-pipeline
// dedup. A name match is the common case. A SpellID match additionally
// catches packs that give a trigger a combined display name — e.g. the
// Enchanter pack's "Speed of the Shissar/Brood" — while linking it to a
// single DB spell (1939). There the trigger's name differs from the
// spell-landed pipeline's resolved DB name ("Speed of the Shissar"), but
// both timers carry the same SpellID, so without this they'd show as two
// separate rows for one cast.
func sameSpellForDedup(existing *ActiveTimer, name string, spellID int) bool {
	if existing.SpellName == name {
		return true
	}
	return spellID > 0 && existing.SpellID == spellID
}

// twinGraceWindow is how old a trigger twin may be and still be absorbed
// by a land. Most twins fire on the land line itself, so dedupGraceWindow
// is plenty. A same-spell twin from a trigger keyed on "You begin casting
// <spell>." (the PoP upgrades sharing an older rank's land text, e.g.
// Swarming Death, Savage Roots) started at the cast line, a whole cast
// time before the land, plus any pushback delay. A flat 3s left a
// second row for every cast longer than that.
func twinGraceWindow(existing *ActiveTimer, spell *db.Spell, landedAt time.Time, sameSpell bool) time.Duration {
	if !sameSpell || spell == nil || !existing.CastAt.Before(landedAt) {
		return dedupGraceWindow
	}
	return castSelfSlowWindow + time.Duration(spell.CastTime)*time.Millisecond
}

// sameLandOrphan reports whether existing is the trigger-pack twin of the
// spell the pipeline just resolved for target (of category): a non-charm
// timer created by a trigger that fired on the same land line (identical
// land timestamp) and carries either no target or that same target. That
// makes it the trigger-pack twin of the spell the pipeline named — e.g. the
// Enchanter pack's broad "Tashanian" trigger firing on the shared
// "<mob> glances nervously about." text while the pipeline resolves the actual
// Tash-line spell cast. onSpellLanded absorbs such an orphan into the
// target-bound timer so the user sees one row (with a target) instead of two.
//
// This isn't detrimental-only: the same shared-land-text ambiguity happens
// for buffs (e.g. Savage Spirit sharing "'s eyes gleam with madness." with
// six other spells) and a broad pack trigger for a differently-named sibling
// fires on that line alongside the pipeline's correct resolution. sameKind
// gates by category family instead of an exact match: detrimentals stay
// grouped via isDetrimentalCategory (a trigger's TimerType only ever produces
// the generic "debuff" category, never the pipeline's more specific
// dot/mez/stun), while buffs — which have no such subtype split — require an
// exact CategoryBuff match on both sides.
//
// existing.TargetName is no longer guaranteed empty: since the trigger
// engine started falling back to the current combat target for capture-less
// triggers (see resolveTimerTarget's caller in trigger/engine.go), a
// same-family trigger with no capture group — like the broad "Rapture" or
// "Tashanian" triggers above — now arrives with a real target already set.
// Requiring an exact target match alongside the empty-target case keeps this
// absorbing that trigger twin without reopening the AoE-mez guard directly
// below, which still needs distinct rows for a same-named timer landed on
// several different mobs.
//
// Charm is excluded — its orphan is intentionally kept distinct (see
// removeOnKill) and never shares a land line with a different spell here.
//
// Target names are compared via normalizeNPCName rather than raw equality:
// the trigger-driven orphan's target may come from the combat-target
// fallback (mid-sentence casing, e.g. "a grimling skullcracker") while the
// spell-landed pipeline's target comes from a sentence-initial log line
// (capitalized article, "A grimling skullcracker") — same NPC, different
// surface form.
func sameLandOrphan(existing *ActiveTimer, target string, landedAt time.Time, category Category) bool {
	var sameKind bool
	if isDetrimentalCategory(category) {
		sameKind = isDetrimentalCategory(existing.Category)
	} else if category == CategoryBuff {
		sameKind = existing.Category == CategoryBuff
	}
	// A buff twin is tied to a spell. A trigger's reuse timer ("Duelist
	// Discipline CD", a buff started with spell id 0 on the same line) is its
	// own row and must survive the land. Detrimental twins can be spell-less
	// (the Slows pack's generic Vas Ren trigger).
	return sameKind &&
		(existing.SpellID > 0 || isDetrimentalCategory(existing.Category)) &&
		(existing.TargetName == "" || normalizeNPCName(existing.TargetName) == normalizeNPCName(target)) &&
		!existing.IsCharm &&
		existing.StartsAt.Equal(landedAt)
}

// Engine watches parsed log events, maintains a live map of active spell
// timers, and broadcasts state changes via WebSocket.
//
// Timers are keyed by (spell name, target). Casting the same spell again on
// the same target replaces (refreshes) its timer; casting on a different
// target creates a separate entry. This is what raid buff tracking needs —
// a Visions of Grandeur cast on three different group members produces three
// independently-tracked timers.
type Engine struct {
	hub           *ws.Hub
	db            *db.DB
	charCtx       CharacterContext
	scopeFn       ScopeProvider
	classFilterFn ClassFilterProvider
	modeFn        ModeProvider
	keepExpiredFn KeepExpiredProvider
	chChainMissFn CHChainMissProvider
	// hiddenDetrimFn reports whether a detrimental spell should never get a
	// timer (user's per-spell "hide" override). nil = nothing hidden.
	hiddenDetrimFn func(spellName string) bool
	// onlyMyCastsFn reports the "Only show spells I cast" setting: under
	// self/cast_by_me scope, drop spells that land on the player but came
	// from someone else. nil (the default) keeps them.
	onlyMyCastsFn func() bool
	// expiredKeepFn returns how long a kept-expired timer lingers before
	// pruneExpired drops it. nil = keepExpiredMaxOverdue for every timer.
	expiredKeepFn ExpiredKeepProvider
	// levelFn returns the active character's level (0 when unknown). Most
	// duration formulas scale with the caster's level; see casterLevelFor.
	levelFn func() int
	// playerInfoFn and others attribute other players' casts to a /who-known
	// level; see caster_attribution.go.
	playerInfoFn PlayerInfoProvider
	others       otherCasts

	mu     sync.Mutex
	timers map[string]*ActiveTimer // keyed by timerKey(spell, target)

	// pendingArms holds trigger-supplied metadata for deferred-render
	// spells (see deferredRenderSpells). Populated by StartExternal,
	// consumed by onSpellLanded, lazily GC'd by pendingArmTTL.
	pendingArms map[string]*pendingArm

	// lastCastSpell and lastCastAt track the most recent EventSpellCast.
	// Used (a) to disambiguate ambiguous EventSpellLanded matches — many
	// spells share identical cast-on text — and (b) historically to
	// correlate "Your spell did not take hold." with a specific cast.
	lastCastSpell string
	lastCastAt    time.Time

	// lastCastLogAt is the cast line's own log timestamp (whole seconds),
	// for comparing with a land line's, which is on the same clock. Against
	// lastCastAt (wall clock when the line was read, a poll later) a land in
	// the same second as its cast looked like it came first, which lost the
	// spawn-id tag on every fast cast.
	lastCastLogAt time.Time

	// lastCastTarget is a best-effort snapshot of lastPipeTarget taken at
	// the moment lastCastSpell/lastCastAt were recorded — i.e. whoever the
	// Zeal pipe said the player had selected when they began casting. Empty
	// when the pipe isn't connected or reported no target. Used to tighten
	// the cast_by_me scope heuristic in onSpellLanded: for single-target
	// spells this lets a landed instance be checked against the specific
	// recipient the player chose, instead of only the spell name and a time
	// window (see recentSelfCastMatches).
	lastCastTarget string

	// lastCastTargetID mirrors lastCastTarget but carries the Zeal pipe's
	// numeric target spawn id (Player.TargetID, v1.4.6+) snapshotted at the
	// same moment. 0 when no id was available (older Zeal, no target
	// selected, or the pipe isn't connected). Used by
	// StartExternal/keyTargetTokenLocked to disambiguate two identically-
	// named mobs the active character personally slowed in quick
	// succession — see that method's doc comment for the (narrow) scope.
	lastCastTargetID int

	// lastCastClaimed is set once a landing of a single-target lastCastSpell
	// on someone else has been taken as the player's own. One cast lands
	// once, so later lands of the same spell (another enchanter mezzing a
	// same-named mob nearby) are someone else's until the next cast.
	lastCastClaimed bool

	// clickableSpellIDs is the set of spell IDs produced by some item's click
	// or proc effect, lazily loaded from the DB on first need (see
	// resolveLandedSpellName). Used as a last resort to disambiguate instant
	// item-clicky land collisions: two differently-named clickies can share
	// identical cast-on-you text and emit no "begin casting" line, but only
	// one is actually produced by an item the player can trigger.
	clickableMu       sync.Mutex
	clickableSpellIDs map[int]bool
	clickableLoaded   bool

	// illusionSpellIDs is the set of spell IDs carrying SPA 58 (Illusion /
	// "play another race"), lazily loaded from the DB. The whole illusion
	// family shares the exact land text "You feel different." /
	// "<name>'s image shimmers.", so an ambiguous land with no disambiguating
	// recent cast can't name the race — candidatesAllIllusion uses this set to
	// recognise "this collision is definitely some illusion" and collapse it
	// to one generic timer instead of mislabeling it (see resolveLandedSpellName).
	illusionMu       sync.Mutex
	illusionSpellIDs map[int]bool
	illusionLoaded   bool

	// stackSpells caches resolved spells by id so onSpellLanded can compare
	// effect slots against existing buff timers under e.mu without a DB
	// query (see buffOverwrites). Filled as spells land or start externally.
	stackSpellMu sync.Mutex
	stackSpells  map[int]*db.Spell

	// ownedItemsFn / ownedClicky* narrow a multi-clicky land collision to the
	// single clicky the active character actually carries. The clicky spell-ID
	// set is derived from the owned item list once and cached; RefreshModifiers
	// (fired on inventory/character change) clears it.
	ownedItemsFn        OwnedItemsProvider
	ownedMu             sync.Mutex
	ownedClickySpellIDs map[int]bool
	ownedClickyLoaded   bool

	// modifier cache: keeps the last-computed contributors per character so
	// the engine doesn't re-parse the Quarmy export on every cast. Invalidated
	// by character change or RefreshModifiers().
	modMu           sync.Mutex
	modCharName     string
	modContribs     []buffmod.Modifier
	modPermIllusion bool

	// pipeCasting is the spell name most recently reported by the Zeal pipe
	// (LabelCastingName, id 134). Empty when the player isn't casting. Used
	// purely for observability — when EventSpellCast fires from the log we
	// cross-check this value and log divergences so the log-side parser can
	// be tightened over time.
	pipeCasting string

	// lastPipeTarget is the most recent target name reported by the Zeal pipe
	// (LabelTargetName, id 28). The pipe resends the current target at ~10 Hz,
	// so HandlePipeTarget tracks the last value and only acts on transitions.
	lastPipeTarget string

	// lastPipeTargetID is the most recent numeric target spawn id reported
	// by the Zeal pipe (Player.TargetID, v1.4.6+ MsgPlayer snapshot).
	// Refreshed on every per-tick snapshot via SetPipeTargetID regardless of
	// whether the name changed — unlike lastPipeTarget it needs no
	// transition/dedup logic, since it's only ever read at the instant
	// EventSpellCast snapshots it into lastCastTargetID. 0 = no target
	// selected, or a pre-1.4.6 Zeal build that doesn't report it.
	lastPipeTargetID int

	// pipeTargetNameChangedAt / pipeTargetIDChangedAt record when
	// lastPipeTarget / lastPipeTargetID last changed value — consulted by
	// settledPipeTargetIDLocked so a name and id that haven't been
	// reported together for at least pipeTargetSettle aren't trusted as
	// describing the same mob (see that const's doc comment).
	pipeTargetNameChangedAt time.Time
	pipeTargetIDChangedAt   time.Time

	// aliveSeenIDs records, per Zeal spawn id, the last time the pipe
	// reported it as the player's LIVE (non-corpse) target — positive
	// evidence that instance is still alive. Refreshed on every settled
	// pipe tick (not just the first sighting) so resolvePendingKillsLocked
	// always has a current answer, not a stale one, to "was this instance
	// being watched alive around the time of an ambiguous kill?" Also used
	// by observeAliveLocked to clear an already-set MaybeDead flag the
	// moment the player retargets that instance and sees it's still alive.
	aliveSeenIDs map[int]time.Time

	// lastAliveClearedID avoids re-scanning every timer on every ~100ms
	// pipe tick just to clear MaybeDead flags for an id that's already been
	// cleared — observeAliveLocked only repeats the scan when the settled
	// id changes.
	lastAliveClearedID int

	// pendingKills queues ambiguous kills awaiting resolution — see
	// pendingKill and resolvePendingKillsLocked.
	pendingKills []pendingKill

	// pipeDeaths records recent death events from the Zeal pipe (see
	// HandlePipeDeath) so an ambiguous log-driven kill of the same name,
	// arriving just before or after, is recognised as already resolved
	// instead of flagging the surviving same-named timers MaybeDead.
	pipeDeaths []pipeDeath

	// deadIDs is every spawn id the pipe reported dead in the last
	// deadIDTTL, until the player sees that id alive again. A spell that
	// landed just before a kill reaches the engine through the log, up to a
	// poll later than the pipe's death event, so without this its timer
	// would start on a mob that's already gone, and nothing would ever
	// clear it. See landedOnDeadLocked.
	deadIDs map[int]time.Time

	// pipeCastStart is the target the pipe showed at the moment it first
	// reported an in-flight cast (SetPipeCasting): the spell's real target,
	// since EQ locks it at cast start. The log's "You begin casting" line
	// reaches Handle a poll later, by when the player may have tabbed to
	// the next mob, often a same-named one, which tagged the timer with the
	// wrong spawn id so the right mob's death never cleared it.
	pipeCastStart pipeCastStart

	// Spell action evidence from the Zeal pipe (see spell_actions.go):
	// recent actions, the correlation computed for each spell land of the
	// log batch being dispatched (by line Seq), the Seq of the raw line the
	// trigger engine is matching right now, and our own spawn id.
	spellActions []*spellAction
	landCorr     map[uint64]landCorrelation
	curLineSeq   uint64
	// selfLands holds, per line of the current batch that landed on the
	// player, the spell ids its text could be (see lineLandsOnSelf).
	selfLands      map[uint64]map[int]bool
	selfSpawnID    int
	lastActionAt   time.Time
	unmatchedLands int

	// pipeBuffSlots is the most recent self-buff slot snapshot from the pipe
	// (Buff0..14, plus 15..20 from game.dll). Stored as a set keyed by spell
	// name. Used for divergence logging; the timer corrections themselves
	// key off the ticked slots (see pipe_buffs.go).
	pipeBuffSlots map[string]bool
	// pipeSelfBuffIDs is the active character's buff window from the pipe as
	// spell ids, in slot order (nil without a pipe snapshot for them). Sent in
	// TimerState so Character Info's Live Buffs shows every buff the client
	// has, including ones the log can't name (another player's HoV shares
	// "You are filled with virtue." with Virtue). pipeSpellIDs caches the
	// name lookups.
	pipeSelfBuffIDs []int
	pipeSpellIDs    map[string]int
	// landInfo caches each spell's self land text and icon for renaming
	// misnamed self buffs from the window (see pipe_rename.go).
	landInfo map[int]spellLandInfo
	// pipeSelfBuffChar is whose window pipeSelfBuffIDs is, and
	// pipeSelfBuffStale marks it as the last one seen before a disconnect.
	pipeSelfBuffChar  string
	pipeSelfBuffStale bool

	// pipeConfirmed marks timers (by key) whose spell the pipe has shown in a
	// ticked buff slot at least once, proving the timer's name matches what
	// the client calls the buff. Only confirmed timers are ever ended by the
	// slot disappearing; see reconcilePipeBuffsLocked.
	pipeConfirmed map[string]bool
	// pipeMissingSince records when a confirmed timer's spell was first seen
	// absent from a non-empty slot snapshot, so a single dropped frame can't
	// end it.
	pipeMissingSince map[string]time.Time
	// pipeTicked marks the timers the latest buff snapshot placed by tick
	// count; server-tick snapping leaves those alone.
	pipeTicked map[string]bool
	// pipeStripCandidate marks confirmed buffs that left the window with
	// more than stripMinRemaining to go and no other buff arriving in the
	// same snapshot; they are reported as stripped once the fade confirms.
	pipeStripCandidate map[string]bool

	// stripFn receives buff/debuff strip callouts (see strip.go).
	// earlyFades and dispelLands are the recent evidence the debuff rule
	// pairs up; dispelSpells caches which spell ids are dispels.
	stripFn      func(StripEvent)
	earlyFades   []earlyFade
	dispelLands  map[string]time.Time
	dispelSpells map[int]bool

	// tick is the active player's server tick phase from Zeal gauge 24, and
	// tickBase / tickSnapped remember each formula timer's own expiry and
	// the value it was last snapped to (see server_tick.go).
	tick        tickClock
	tickBase    map[string]time.Time
	tickSnapped map[string]time.Time

	// lastDivergenceFromPipe / lastDivergenceFromTimers hold a sorted,
	// joined form of the divergence sets we most recently emitted to the
	// log. SetPipeBuffSlots receives a new snapshot multiple times per
	// second; without this cache we'd repeat the same "pipe has buff slot,
	// timers don't" line on every pulse, flooding the console with
	// identical noise for the duration of a long-running buff (KEI,
	// Aegolism, etc.).
	lastDivergenceFromPipe   string
	lastDivergenceFromTimers string

	// pipePetID is the player's pet spawn id from the Zeal v1.4.6+ MsgPlayer
	// snapshot (nil when older Zeal, or when there is no pet). pipePetMisses
	// counts consecutive nil observations since the last non-nil id so a
	// single dropped frame doesn't read as "pet gone" — see SetPipePetID.
	pipePetID     *int
	pipePetMisses int
	// pipePetFeedAt is when SetPipePetID last ran: a recent call means the
	// pipe is reporting pet ids, so "no pet" from it is meaningful.
	pipePetFeedAt time.Time

	// pendingCharm is the player's in-flight charm cast awaiting its outcome
	// (see charm.go); charmSeq numbers casts so a stale confirm is ignored.
	pendingCharm *pendingCharm
	charmSeq     uint64
	// charmCast is the player's latest charm cast-begin, kept in every
	// tracking mode so a failed cast can drop the timer the Enchanter pack
	// started on that cast line (see dropFailedCharmTimer).
	charmCast charmCastRecord
	// charmReplaced holds running charm timers that a charm timer started
	// by charmCast overwrote, so a failed cast can put them back.
	charmReplaced []*ActiveTimer

	// petNameFn reports the player's live pet name ("" when none), so a
	// same-named mob's death doesn't clear the pet's buff timers. nil means
	// no pet awareness.
	petNameFn func() string

	// nextStackIndex counts firings per spell name for stacking timers
	// (StartExternal's stack param), giving each fired instance a unique,
	// monotonically increasing suffix regardless of how many land in the
	// same log second.
	nextStackIndex map[string]uint64
}

// SetHiddenDetrimProvider wires the user's per-spell "hide" override for
// detrimental timers (config Preferences.DetrimSpellOverrides). Spells it
// reports true for never get a timer. nil (the default) hides nothing.
func (e *Engine) SetHiddenDetrimProvider(fn func(spellName string) bool) {
	e.mu.Lock()
	e.hiddenDetrimFn = fn
	e.mu.Unlock()
}

// SetOnlyMyCastsProvider wires the "Only show spells I cast" setting (config
// SpellTimer.OnlyMyCasts). See onlyMyCastsFn.
func (e *Engine) SetOnlyMyCastsProvider(fn func() bool) {
	e.mu.Lock()
	e.onlyMyCastsFn = fn
	e.mu.Unlock()
}

func (e *Engine) onlyMyCasts() bool {
	e.mu.Lock()
	fn := e.onlyMyCastsFn
	e.mu.Unlock()
	return fn != nil && fn()
}

// SetPetNameProvider wires the player's live pet name ("" when there is no
// pet). removeOnKill uses it to keep the pet's buff timers when a same-named
// mob dies — common with charm pets, which are usually one of the zone's
// many identically named NPCs. fn must not call back into the engine while
// holding its own lock: it is called without e.mu held.
func (e *Engine) SetPetNameProvider(fn func() string) {
	e.mu.Lock()
	e.petNameFn = fn
	e.mu.Unlock()
}

// SetExpiredKeepProvider wires the user's linger caps for kept-expired timers
// (see ExpiredKeepProvider). nil (the default) keeps every expired timer for
// keepExpiredMaxOverdue.
func (e *Engine) SetExpiredKeepProvider(fn ExpiredKeepProvider) {
	e.mu.Lock()
	e.expiredKeepFn = fn
	e.mu.Unlock()
}

// expiredKeepFor returns how long t may linger past expiry with keep-expired
// on. Must be called with e.mu held.
func (e *Engine) expiredKeepFor(t *ActiveTimer) time.Duration {
	if e.expiredKeepFn == nil {
		return keepExpiredMaxOverdue
	}
	return e.expiredKeepFn(t.SpellName, t.Category != CategoryBuff)
}

// SetLevelProvider wires the active character's level lookup used for
// level-scaled buff durations. nil (the default) uses defaultCasterLevel.
func (e *Engine) SetLevelProvider(fn func() int) {
	e.mu.Lock()
	e.levelFn = fn
	e.mu.Unlock()
}

// casterLevelFor returns the level to run spell's duration formula at.
// castByMe uses the active character's real level. Another player's cast
// uses their /who-known level when the cast can be attributed to them (see
// otherCasterLevel); otherwise, or when a level is unknown, it assumes
// defaultCasterLevel.
func (e *Engine) casterLevelFor(spell *db.Spell, castByMe bool, target string, landedAt time.Time) int {
	if castByMe {
		if e.levelFn != nil {
			if lvl := e.levelFn(); lvl > 0 {
				return lvl
			}
		}
		return defaultCasterLevel
	}
	if lvl, ok := e.otherCasterLevel(spell, target, landedAt); ok {
		return lvl
	}
	return defaultCasterLevel
}

// activeLevel returns the active character's level, or defaultCasterLevel
// when unknown.
func (e *Engine) activeLevel() int {
	if e.levelFn != nil {
		if lvl := e.levelFn(); lvl > 0 {
			return lvl
		}
	}
	return defaultCasterLevel
}

// activeCanCast reports whether the active character's class can cast spell
// at their current level — the best "was this mine?" signal a trigger fire
// has, since raw-line triggers run before the parsed cast event records
// lastCastSpell.
func (e *Engine) activeCanCast(spell *db.Spell) bool {
	if e.charCtx == nil || e.levelFn == nil {
		return false
	}
	_, _, class := e.charCtx()
	return canCastAt(spell, class, e.levelFn())
}

// NewEngine returns an initialised Engine ready to receive log events.
// charCtx may be nil (timers fall back to base / unextended duration).
// scopeFn may be nil (engine behaves as if scope is "anyone").
// classFilterFn may be nil (no class-castability filtering).
// modeFn may be nil (engine behaves as if mode is "auto").
// ownedItemsFn may be nil (no clicky-collision narrowing by inventory).
// keepExpiredFn may be nil (expired timers are dropped on expiry).
// chChainMissFn may be nil (CH-chain possible-miss flagging runs unconditionally).
func NewEngine(hub *ws.Hub, database *db.DB, charCtx CharacterContext, scopeFn ScopeProvider, classFilterFn ClassFilterProvider, modeFn ModeProvider, ownedItemsFn OwnedItemsProvider, keepExpiredFn KeepExpiredProvider, chChainMissFn CHChainMissProvider) *Engine {
	return &Engine{
		hub:            hub,
		db:             database,
		charCtx:        charCtx,
		scopeFn:        scopeFn,
		classFilterFn:  classFilterFn,
		modeFn:         modeFn,
		ownedItemsFn:   ownedItemsFn,
		keepExpiredFn:  keepExpiredFn,
		chChainMissFn:  chChainMissFn,
		timers:         make(map[string]*ActiveTimer),
		pendingArms:    make(map[string]*pendingArm),
		nextStackIndex: make(map[string]uint64),
		aliveSeenIDs:   make(map[int]time.Time),
	}
}

// keepExpired reports whether expired timers should linger as overdue
// reminders (the user's "keep expired timers" option). Defaults to false.
func (e *Engine) keepExpired() bool {
	return e.keepExpiredFn != nil && e.keepExpiredFn()
}

// trackingMode returns the user's currently-configured mode, defaulting to
// "auto" when the provider is absent or returns an unknown value.
func (e *Engine) trackingMode() string {
	if e.modeFn == nil {
		return modeAuto
	}
	switch e.modeFn() {
	case modeTriggersOnly:
		return modeTriggersOnly
	default:
		return modeAuto
	}
}

// trackingScope returns the user's currently-configured scope, defaulting to
// "cast_by_me" when the provider is absent or returns an empty/unknown value.
func (e *Engine) trackingScope() string {
	if e.scopeFn == nil {
		return scopeCastByMe
	}
	switch s := e.scopeFn(); s {
	case scopeSelf:
		return scopeSelf
	case scopeAnyone:
		return scopeAnyone
	default:
		return scopeCastByMe
	}
}

// RefreshModifiers clears the cached buffmod contributors so the next cast
// will recompute from the current Quarmy export. Call when the active
// character's inventory or AAs are known to have changed (e.g. zeal watcher
// detected a new export).
func (e *Engine) RefreshModifiers() {
	e.modMu.Lock()
	e.modCharName = ""
	e.modContribs = nil
	e.modPermIllusion = false
	e.modMu.Unlock()

	// The owned-clicky set is derived from the same inventory export, so drop
	// it too — the next ambiguous clicky land recomputes against current bags.
	e.ownedMu.Lock()
	e.ownedClickyLoaded = false
	e.ownedClickySpellIDs = nil
	e.ownedMu.Unlock()
}

// Start runs the background ticker that prunes expired timers and broadcasts
// current state once per second. Blocks until ctx is cancelled.
func (e *Engine) Start(ctx context.Context) {
	ticker := time.NewTicker(broadcastInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.pruneExpired()
			e.broadcast()
		}
	}
}

// Handle processes a single parsed log event.
//
// Timer creation is driven exclusively by EventSpellLanded — the cast-begin
// event only records the spell name so an ambiguous later land event can be
// disambiguated. Resist / interrupt / did-not-take-hold mean the spell never
// landed and therefore no timer was ever created; these handlers only clear
// the recorded last-cast so a stale value can't bind to an unrelated spell.
func (e *Engine) Handle(ev logparser.LogEvent) {
	switch ev.Type {
	case logparser.EventSpellCast:
		data, ok := ev.Data.(logparser.SpellCastData)
		if !ok {
			slog.Debug("timer-debug: spell-cast event with bad payload", "data_type", fmt.Sprintf("%T", ev.Data))
			return
		}
		e.mu.Lock()
		e.lastCastSpell = data.SpellName
		e.lastCastAt = time.Now()
		e.lastCastLogAt = ev.Timestamp
		if e.lastCastLogAt.IsZero() {
			e.lastCastLogAt = e.lastCastAt
		}
		e.lastCastTarget = e.lastPipeTarget
		e.lastCastTargetID = e.lastPipeTargetID
		e.lastCastClaimed = false
		// Prefer the target the pipe showed when this cast began: the
		// current one may already be the next mob (see pipeCastStart).
		if cs := e.pipeCastStart; strings.EqualFold(cs.spell, data.SpellName) &&
			e.lastCastAt.Sub(cs.at) <= pipeCastStartWindow {
			e.lastCastTarget = cs.target
			e.lastCastTargetID = cs.id
		}
		castTarget, castTargetID := e.lastCastTarget, e.lastCastTargetID
		// Cross-check: if Zeal is reporting a different in-flight cast than
		// the log, that's a parser miss worth investigating. Logged once per
		// cast event so this can't spam during fast cast chains.
		pipeName := e.pipeCasting
		e.mu.Unlock()
		if pipeName != "" && pipeName != data.SpellName {
			slog.Info("zealpipe-divergence: log cast != pipe cast",
				"log_spell", data.SpellName, "pipe_spell", pipeName, "ts", ev.Timestamp)
		}
		slog.Debug("timer-debug: spell-cast recorded (awaiting land)", "spell", data.SpellName, "ts", ev.Timestamp)
		e.recordCharmCast(ev.Timestamp, data.SpellName, castTarget, castTargetID)

	case logparser.EventSpellLanded:
		data, ok := ev.Data.(logparser.SpellLandedData)
		if !ok {
			return
		}
		e.onSpellLandedSeq(ev.Timestamp, ev.Seq, data)

	case logparser.EventSpellDidNotTakeHold,
		logparser.EventSpellInterrupt,
		logparser.EventSpellResist:
		// Spell never landed — nothing to remove. Clear the recorded last
		// cast so it can't accidentally disambiguate an unrelated future
		// landed event.
		e.mu.Lock()
		e.lastCastSpell = ""
		e.lastCastAt = time.Time{}
		e.lastCastLogAt = time.Time{}
		e.lastCastTarget = ""
		e.lastCastTargetID = 0
		e.lastCastClaimed = false
		e.pendingCharm = nil
		e.mu.Unlock()
		e.dropFailedCharmTimer(ev.Timestamp)

	case logparser.EventSpellFade:
		// "Your X spell has worn off." — the caster's notice that one of
		// THEIR spells faded from someone else, in practice a detrimental on
		// a mob (mez break, tash/slow expiry). The line names no target, so
		// see removeFadedDetrimental for how the instance is picked. A
		// self-keyed timer is still tried first for back-compat.
		data, ok := ev.Data.(logparser.SpellFadeData)
		if !ok || data.SpellName == "" {
			return
		}
		key := timerKey(data.SpellName, e.activePlayerName())
		e.mu.Lock()
		_, self := e.timers[key]
		e.mu.Unlock()
		if self {
			e.removeTimer(key)
			return
		}
		e.removeFadedDetrimental(data.SpellName, ev.Timestamp)

	case logparser.EventSpellFadeFrom:
		// "Tashanian effect fades from Soandso." — target is in the event.
		data, ok := ev.Data.(logparser.SpellFadeFromData)
		if !ok || data.SpellName == "" {
			return
		}
		// Remove the entry for this exact (spell, target). Some spell-fade
		// messages use a short form of the name (e.g. "Tashanian" for the
		// Tashan line) which still matches the DB spell name we keyed under.
		e.removeTimer(timerKey(data.SpellName, data.TargetName))

	case logparser.EventIllusionFade:
		// "Your illusion fades." or "You forget Illusion: X." — neither names
		// the race, and only one illusion can be active at a time per player,
		// so wipe every "Illusion: …" timer keyed to the active player.
		e.removeIllusionsForPlayer(e.activePlayerName())

	case logparser.EventCharmBroken:
		// "Your charm spell has worn off." — EQ emits this generic line for
		// every charm spell (Charm/Beguile/Cajoling Whispers/Allure/Dictate/
		// Boltran's Agacerie), never a per-name "Your <spell> spell has worn
		// off." So a charm timer's worn-off pattern can't match it and the
		// EventSpellFade path never sees it (the parser routes it here). Only
		// one charm is active at a time, so clear every charm timer — the same
		// charm-break signal the combat tracker uses to release the pet.
		e.mu.Lock()
		e.pendingCharm = nil
		e.mu.Unlock()
		e.removeCharmTimers()

	case logparser.EventZone:
		// Zoning no longer clears timers — buffs survive a zone change in
		// EQ, and persisting them lets the user keep tracking long-running
		// raid buffs across zone lines.
		//
		// The spawn-id evidence caches ARE flushed, though: EQMacEmu hands
		// out spawn ids fresh per zone-in, so a same-numbered id in the new
		// zone almost certainly names a different mob than it did in the
		// old one. Carrying aliveSeenIDs or pendingKills across the zone
		// line risks either false "still alive" evidence or a
		// MaybeDead flag landing on an unrelated new spawn that happens to
		// reuse the id.
		e.mu.Lock()
		e.aliveSeenIDs = make(map[int]time.Time)
		e.pendingKills = nil
		e.pipeDeaths = nil
		e.deadIDs = nil
		e.lastAliveClearedID = 0
		e.mu.Unlock()

	case logparser.EventDeath:
		// Active player death: EQ strips every buff (and detrimental) from you
		// when you die, so clear all timers targeting the active player. Buffs
		// we put on OTHER players (and debuffs on mobs) remain — keeping those
		// alive through our own death is the whole reason buffs-on-others don't
		// reset here. removeSelfTimers matches both the resolved character name
		// and the literal "You" placeholder.
		e.removeSelfTimers()

	case logparser.EventKill:
		// Something we (or a group member) just killed. If it had any of
		// our timers (mez, debuffs, DoTs, or even a buff we put on it),
		// drop them — they're no longer accurate.
		data, ok := ev.Data.(logparser.KillData)
		if !ok || data.Target == "" {
			return
		}
		// Only a self-kill ("You have slain X!") licenses using the pipe's
		// last-known target spawn id to disambiguate below — it's the active
		// character's own selected target, so it means nothing for a kill
		// credited to a groupmate or reported passively (no killer at all).
		e.removeOnKill(data.Target, false, data.Killer == "You")
	}
}

// activePlayerName returns the active character's display name, used as the
// implicit target of cast_on_you / "Your X spell has worn off." messages.
// Falls back to the literal "You" when no character context is configured —
// this only happens in tests and during early startup.
func (e *Engine) activePlayerName() string {
	if e.charCtx == nil {
		return "You"
	}
	_, name, _ := e.charCtx()
	if name == "" {
		return "You"
	}
	return name
}

// GetState returns a point-in-time snapshot of all active timers.
func (e *Engine) GetState() TimerState {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.snapshot(time.Now())
}

// ActiveCharm reports the running charm timer's spell, bound target name and
// expiry (the newest one, should more than one linger). Unlike GetState it
// builds no snapshot, so the pet overlay can poll it on every pipe tick.
func (e *Engine) ActiveCharm() (spell, target string, expiresAt time.Time, ok bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	var best *ActiveTimer
	for _, t := range e.timers {
		if t.IsCharm && (best == nil || t.StartsAt.After(best.StartsAt)) {
			best = t
		}
	}
	if best == nil {
		return "", "", time.Time{}, false
	}
	return best.SpellName, best.TargetName, best.ExpiresAt, true
}

// SpellsOnTarget returns the spell names of the live (not yet expired or
// overdue), non-charm timers on target — what the pet overlay's buff watch
// list checks the pet against. Names match normalized, like removeOnKill.
func (e *Engine) SpellsOnTarget(target string) []string {
	norm := normalizeNPCName(target)
	if norm == "" {
		return nil
	}
	now := time.Now()
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []string
	for _, t := range e.timers {
		if !t.IsCharm && t.ExpiresAt.After(now) && normalizeNPCName(t.TargetName) == norm {
			out = append(out, t.SpellName)
		}
	}
	return out
}

// SetPipeCasting records the current in-flight cast as reported by the Zeal
// pipe (LabelCastingName, id 134). Empty value means "not casting." The
// engine consults this value during EventSpellCast to detect parser
// divergence; it has no other side effects in this stage.
func (e *Engine) SetPipeCasting(name string) {
	name = strings.TrimSpace(name)
	e.mu.Lock()
	if name != "" && name != e.pipeCasting {
		e.pipeCastStart = pipeCastStart{
			spell:  name,
			target: e.lastPipeTarget,
			id:     e.lastPipeTargetID,
			at:     time.Now(),
		}
	}
	e.pipeCasting = name
	e.mu.Unlock()
}

// HandlePipeTarget consumes the player's current target name from the Zeal
// pipe (LabelTargetName, id 28) and uses the corpse form as a death signal for
// detrimental timers.
//
// When a mob dies while the player still has it selected, Zeal flips the
// target name to "<Name>'s corpse". That corpse form is an unambiguous,
// always-in-range death signal — unlike the log's slain-line, which never
// reaches a caster standing far from a raid boss. On the transition into a
// corpse target we drop any detrimental timers keyed to that NPC, the same
// cleanup the log-driven EventKill path performs via removeOnKill. This path
// passes viaCorpseTarget=true: a corpse means the player had that exact mob
// selected as it died, so unlike a log kill line it also clears a matching
// charm timer (the player deliberately killed their own charmed pet).
//
// The pipe resends the current target at ~10 Hz, so we de-dupe against the
// last seen name and act only when it changes; non-corpse and empty targets
// just update the de-dupe state. Limitation: Zeal only exposes the player's
// own target, so a debuff lingers if the caster retargets away before the boss
// dies — the log path remains the fallback for that case.
func (e *Engine) HandlePipeTarget(name string) {
	name = strings.TrimSpace(name)
	e.mu.Lock()
	if name == e.lastPipeTarget {
		e.mu.Unlock()
		return
	}
	e.lastPipeTarget = name
	e.pipeTargetNameChangedAt = time.Now()
	e.mu.Unlock()

	if base, ok := parseCorpseTarget(name); ok {
		e.removeOnKill(base, true, true)
	}
}

// SetPipeTargetID records the player's current target spawn id from the
// Zeal pipe's per-tick MsgPlayer snapshot (Player.TargetID, v1.4.6+). nil
// means no target selected, or a pre-1.4.6 Zeal build that doesn't report
// it — stored as 0, which keyTargetTokenLocked treats as "no id available."
//
// Unlike SetPipePetID this needs no debounce: nothing reacts to the value
// changing on its own. It's read once, at the instant EventSpellCast
// snapshots it into lastCastTargetID, so a single stale or missed frame
// can't misattribute anything for THAT purpose.
//
// It also feeds the alive-evidence side of removeOnKill's ambiguous-kill
// handling: whenever the id is non-zero, the current target isn't a
// corpse, and the (name, id) pair has settled (see
// settledPipeTargetIDLocked), that id is recorded as observed alive right
// now — see observeAliveLocked.
func (e *Engine) SetPipeTargetID(id *int) {
	e.mu.Lock()
	newID := 0
	if id != nil {
		newID = *id
	}
	if newID != e.lastPipeTargetID {
		e.lastPipeTargetID = newID
		e.pipeTargetIDChangedAt = time.Now()
	}
	if newID != 0 {
		if _, isCorpse := parseCorpseTarget(e.lastPipeTarget); !isCorpse {
			now := time.Now()
			if settled := e.settledPipeTargetIDLocked(now); settled != 0 {
				e.observeAliveLocked(settled, now)
			}
		}
	}
	e.mu.Unlock()
}

// settledPipeTargetIDLocked returns lastPipeTargetID, or 0 if it's unset or
// either it or lastPipeTarget changed more recently than pipeTargetSettle
// ago — meaning the pair might describe two different mobs rather than the
// same one (see pipeTargetSettle's doc comment). Caller must hold e.mu.
func (e *Engine) settledPipeTargetIDLocked(now time.Time) int {
	if e.lastPipeTargetID == 0 {
		return 0
	}
	if now.Sub(e.pipeTargetNameChangedAt) < pipeTargetSettle {
		return 0
	}
	if now.Sub(e.pipeTargetIDChangedAt) < pipeTargetSettle {
		return 0
	}
	return e.lastPipeTargetID
}

// observeAliveLocked records id as confirmed alive at now — the Zeal pipe
// currently has it selected as a live, non-corpse target — and, the first
// time this settled id is observed since the last one, clears MaybeDead
// from any timer already flagged under it: the player has retargeted that
// exact instance and it's still walking around, which is stronger evidence
// than the ambiguous kill that flagged it. Caller must hold e.mu.
func (e *Engine) observeAliveLocked(id int, now time.Time) {
	if e.aliveSeenIDs == nil {
		e.aliveSeenIDs = make(map[int]time.Time)
	}
	e.aliveSeenIDs[id] = now
	// Seen alive again: the id belongs to a new spawn now.
	delete(e.deadIDs, id)
	if id == e.lastAliveClearedID {
		return
	}
	e.lastAliveClearedID = id
	for k, t := range e.timers {
		if t.MaybeDead && parseKeyTargetID(k) == id {
			t.MaybeDead = false
		}
	}
}

// petLossMissThreshold is how many consecutive nil pet-id observations must
// arrive before SetPipePetID treats the pet as gone. Zeal omits pet_id when
// PetID <= 0, which is normally a real "no pet" but can flicker for a single
// frame around a zone line or a gate; requiring a short streak rides that out.
// At the default ~100 ms pipe cadence this is ~300 ms — imperceptible, but
// enough to avoid clearing a still-valid charm timer on one dropped frame.
const petLossMissThreshold = 3

// SetPipePetID consumes the player's pet spawn id from the Zeal v1.4.6 MsgPlayer
// snapshot. It is the one authoritative "the charmed pet is gone" signal we
// have: EQ writes no "Your charm spell has worn off." line when a charmed pet
// is killed under the player's control (confirmed with enchanters), so a charm
// timer would otherwise linger to its natural expiry after the pet dies.
//
// Two transitions clear all charm timers (only one charm is active per
// character, mirroring removeCharmTimers on EventCharmBroken):
//   - had an id, now nil for petLossMissThreshold consecutive frames — the pet
//     despawned (killed, /pet get lost, charm expired, zoned away from it);
//   - the id changed to a different non-nil value — the previous pet is gone
//     and a fresh charm has taken hold (the new charm's land line starts its
//     own timer).
//
// A nil id when we already had nil (no pet, older Zeal) is a no-op, so this is
// safe to call every frame and safe on any Zeal build.
func (e *Engine) SetPipePetID(id *int) {
	e.mu.Lock()
	e.pipePetFeedAt = time.Now()
	prev := e.pipePetID
	var lost, changed bool
	switch {
	case id == nil:
		if prev != nil {
			e.pipePetMisses++
			if e.pipePetMisses >= petLossMissThreshold {
				lost = true
				e.pipePetID = nil
				e.pipePetMisses = 0
			}
		}
	default: // id != nil
		if prev != nil && *prev != *id {
			changed = true
		}
		e.pipePetID = id
		e.pipePetMisses = 0
	}
	e.mu.Unlock()

	if lost || changed {
		slog.Debug("timer-debug: pipe pet id signals charm end", "lost", lost, "changed", changed)
		e.removeCharmTimers()
	}
}

// ResetPipePetID drops the tracked pet id without firing the charm-end path.
// Called when the Zeal pipe disconnects — the pet may still be alive; we've
// just lost the feed, so falling back to the name-based path (and the timer's
// own expiry) is correct, not clearing the timer.
func (e *Engine) ResetPipePetID() {
	e.mu.Lock()
	e.pipePetFeedAt = time.Time{}
	e.pipePetID = nil
	e.pipePetMisses = 0
	e.mu.Unlock()
}

// ResetPipeTargetTracking drops the spawn-id evidence caches used to
// disambiguate same-named kills (aliveSeenIDs, pendingKills — see
// removeOnKill and resolvePendingKillsLocked). Called when the Zeal pipe
// disconnects: a fresh connection (or a different Zeal session entirely,
// e.g. the player relaunching EQ) can't be trusted to still describe the
// same mobs these caches remember. Timers themselves are untouched — they
// still clear via the log-driven fallback, duration expiry, or dismissal.
func (e *Engine) ResetPipeTargetTracking() {
	e.mu.Lock()
	e.aliveSeenIDs = make(map[int]time.Time)
	e.pendingKills = nil
	e.deadIDs = nil
	e.pipeCastStart = pipeCastStart{}
	e.lastAliveClearedID = 0
	e.spellActions = nil
	e.mu.Unlock()
}

// StartExternal adds a timer not driven by a log cast event. Used by the
// trigger engine when a user-defined trigger with timer_type set matches a
// log line. Recasts within the dedup window — including ones triggered by
// the spell-landed pipeline for a real spell of the same name — are
// suppressed so the more specific path (whichever fired first) wins.
//
// Category is a plain string (to avoid a dependency cycle from the trigger
// package) and must be one of "buff", "debuff", "mez", "dot", "stun";
// anything else is treated as "debuff". durationSecs must be > 0.
//
// displayThresholdSecs lets a trigger override the user's global buff /
// detrim display threshold for the timer it creates. > 0 means "only show
// when remaining time is at or below this value"; 0 means "let the
// frontend resolve against the global default for my category".
//
// spellID, when > 0, links the timer back to a DB spell so the engine can
// apply the active character's item/AA duration focuses to durationSecs —
// matching the spell-landed pipeline. 0 means "use durationSecs as given"
// (custom triggers without a spell anchor, tests).
//
// stack is a variadic trailing bool (pass none, or exactly one) so every
// existing caller — production and the many test call sites below — compiles
// unchanged; only the trigger engine's stacking path passes true. When true,
// this firing gets its own independent timer row instead of restarting/
// overwriting any existing same-name timer — the "stack timers" trigger
// option (Trigger.TimerStack). Only meaningful alongside category "custom".
func (e *Engine) StartExternal(name string, category string, durationSecs, displayThresholdSecs float64, startedAt time.Time, alerts json.RawMessage, spellID int, targetName, barColor string, pinned bool, customGroup string, targetIsCaster bool, stack ...bool) {
	stacking := len(stack) > 0 && stack[0]
	e.startExternal(name, category, durationSecs, displayThresholdSecs, startedAt, alerts, spellID, targetName, barColor, pinned, customGroup, targetIsCaster, stacking, externalPolicy{})
}

// externalPolicy is the opt-in encounter behaviour of a trigger's custom
// timer (Trigger.TimerIfIdle / Trigger.TimerClearOnContextChange).
type externalPolicy struct {
	// ifIdle keeps a running timer's original deadline: a start whose key
	// already holds an unexpired timer is refused instead of restarting it.
	ifIdle bool
	// clearOnContext marks the timer for removal by ClearContextTimers.
	clearOnContext bool
}

// StartExternalWithPolicy is StartExternal for a non-stacking custom timer
// with the trigger's encounter options (see externalPolicy). It reports
// whether the timer was started; false means ifIdle refused it because the
// same timer is still running, so the trigger engine can skip that firing's
// actions too.
func (e *Engine) StartExternalWithPolicy(ifIdle, clearOnContext bool, name, category string, durationSecs, displayThresholdSecs float64, startedAt time.Time, alerts json.RawMessage, spellID int, targetName, barColor string, pinned bool, customGroup string, targetIsCaster bool) bool {
	policy := externalPolicy{ifIdle: ifIdle, clearOnContext: clearOnContext}
	return e.startExternal(name, category, durationSecs, displayThresholdSecs, startedAt, alerts, spellID, targetName, barColor, pinned, customGroup, targetIsCaster, false, policy)
}

// ClearContextTimers removes every timer started with
// StartExternalWithPolicy clearOnContext. Called by the trigger engine on a zone
// change, an active-character change, or a log replay starting/ending.
func (e *Engine) ClearContextTimers() {
	e.mu.Lock()
	removed := 0
	for k, t := range e.timers {
		if t.clearOnContext {
			delete(e.timers, k)
			removed++
		}
	}
	if removed == 0 {
		e.mu.Unlock()
		return
	}
	snap := e.snapshot(time.Now())
	e.mu.Unlock()
	slog.Debug("timer-debug: context timers cleared", "removed", removed)
	e.hub.Broadcast(ws.Event{Type: WSEventTimers, Data: snap})
}

func (e *Engine) startExternal(name string, category string, durationSecs, displayThresholdSecs float64, startedAt time.Time, alerts json.RawMessage, spellID int, targetName, barColor string, pinned bool, customGroup string, targetIsCaster bool, stacking bool, policy externalPolicy) bool {
	if name == "" || durationSecs <= 0 {
		return false
	}
	cat := Category(category)
	switch cat {
	case CategoryBuff, CategoryDebuff, CategoryMez, CategoryDot, CategoryStun, CategoryCHChain, CategoryCHChain2, CategoryCustom:
	default:
		cat = CategoryDebuff
	}
	if isDetrimentalCategory(cat) && isMountName(targetName) {
		return false // see onSpellLandedSeq
	}

	var resolvedIcon int
	var isCharm bool
	var spell *db.Spell
	if spellID > 0 && e.db != nil {
		if s, err := e.db.GetSpell(spellID); err == nil && s != nil {
			spell = s
			// The matched line may be this detrimental landing on the player,
			// e.g. a revenant's Bond of Death. The line names no target, so
			// the trigger engine filled in the current combat target, which
			// showed the mob's own spell as the player's DoT on that mob. Put
			// it on the player, or drop it under "Only show spells I cast".
			// A boss recast timer (targetIsCaster) is about the caster.
			if isDetrimentalCategory(cat) && !targetIsCaster && e.lineLandsOnSelf(spell) {
				if e.trackingScope() != scopeAnyone && e.onlyMyCasts() &&
					!e.selfLandIsMine(landCorrelation{}, spell.Name, spell) {
					slog.Debug("timer-debug: external start skipped (only my casts, cast by someone else)",
						"name", name)
					return true // not an if-idle refusal: the trigger's alerts still fire
				}
				targetName = e.activePlayerName()
			}
			// A custom timer's duration is whatever the trigger author typed
			// (often a recast/cooldown, not the spell's buff duration) even
			// when it's linked back to a spell for its icon — e.g. a "New
			// Trigger from Spell" timer built from an AA like Paragon or
			// Savagery. Re-extending that typed value by the caster's own
			// AA/item duration foci double-counts an extension the editor
			// never applied when it seeded the duration, making the timer
			// outlast the real buff. Buff/detrimental categories still get
			// modifiers applied, matching the automatic spell-landed pipeline.
			if cat != CategoryCustom {
				durationSecs = e.rescaleFormulaDuration(spell, durationSecs, targetName, startedAt)
				durationSecs = playerIllusionFloor(spell,
					e.applyDurationModifiers(spell, durationSecs))
			}
			resolvedIcon = spell.NewIcon
			isCharm = isCharmSpell(spell)
			e.rememberStackSpell(spell)
		}
	}

	caster := e.activePlayerName()

	e.mu.Lock()
	e.gcPendingArmsLocked(time.Now())

	// targetName is non-empty only when the firing trigger captured a target
	// (TimerTargetCapture) — e.g. a group buff landing on a party member. It
	// becomes part of the composite key so casting the same buff on several
	// people tracks one row each, exactly like the spell-landed pipeline. When
	// empty (most custom triggers, self-buffs, the self-cast branch of an
	// alternation) the key namespaces by name alone; the same-spell-name dedup
	// below still avoids a duplicate row when the spell-landed pipeline already
	// created one for the same buff.
	//
	// keyTargetTokenLocked additionally appends a disambiguating spawn-id
	// suffix when this firing can be confidently attributed to the active
	// character's own very recent cast landing on their live target (see its
	// doc comment) — separating two identically-named targets (e.g. two "a
	// gnoll"s) the player personally slowed in quick succession into
	// independent rows instead of colliding on name alone.
	token := e.triggerCorrelatedTokenLocked(spell, targetName)
	if token == "" {
		token = e.keyTargetTokenLocked(spell, targetName, startedAt)
	}
	key := timerKey(name, token)
	// Only a spawn-id-tagged key is checked here: a trigger timer named
	// after a dead mob (a respawn timer off "You have slain X!") is meant
	// to start on a death.
	if id := parseKeyTargetID(key); id != 0 && e.deadIDLocked(id) {
		e.mu.Unlock()
		slog.Debug("timer-debug: external start skipped (target already dead)",
			"name", name, "key", key)
		return false
	}

	// IfIdle: the same timer is still counting down, so keep its original
	// deadline rather than restarting it. An expired row (e.g. a pinned
	// timer left at 0) doesn't count as running.
	if policy.ifIdle {
		if existing := e.timers[key]; existing != nil && existing.ExpiresAt.After(time.Now()) {
			e.mu.Unlock()
			slog.Debug("timer-debug: if-idle start refused, timer still running",
				"name", name,
				"remaining_secs", time.Until(existing.ExpiresAt).Seconds(),
			)
			return false
		}
	}

	// A stacking firing always gets its own row: skip the deferred-render
	// mez path (which is keyed by name and would otherwise swallow it into
	// a pendingArm) and uniquify the key with a per-name counter so it can
	// never collide with — or be overwritten by — another stacked instance.
	// Deliberately not gated on category here: only trigger-driven
	// CategoryCustom firings ever pass stack=true (see the trigger engine),
	// so this never interacts with the spell-landed pipeline's buff/debuff/
	// mez timers.
	if stacking {
		e.nextStackIndex[key]++
		key = key + stackKeySep + strconv.FormatUint(e.nextStackIndex[key], 10)
		e.evictOldestStackedLocked(name)
		timer := &ActiveTimer{
			ID:                   key,
			SpellName:            name,
			SpellID:              spellID,
			TargetName:           targetName,
			Icon:                 resolvedIcon,
			Category:             cat,
			CastAt:               startedAt,
			StartsAt:             startedAt,
			ExpiresAt:            startedAt.Add(time.Duration(durationSecs * float64(time.Second))),
			DurationSeconds:      durationSecs,
			DisplayThresholdSecs: displayThresholdSecs,
			TargetIsCaster:       targetIsCaster,
			TimerAlerts:          alerts,
			BarColor:             barColor,
			Pinned:               pinned,
			CustomGroup:          customGroup,
			IsCharm:              isCharm,
			Stacked:              true,
			CasterCharacter:      caster,
		}
		e.timers[key] = timer
		snap := e.snapshot(time.Now())
		e.mu.Unlock()

		slog.Debug("timer-debug: stacked external timer started (trigger-driven)",
			"name", name,
			"category", cat,
			"duration_secs", durationSecs,
			"active_timer_count", len(snap.Timers),
		)
		e.hub.Broadcast(ws.Event{Type: WSEventTimers, Data: snap})
		return true
	}

	// Deferred-render path: spells in deferredRenderSpells (currently the
	// three mez spells with shared land text) stash trigger metadata as a
	// pendingArm and DO NOT create a visible timer. The spell-landed
	// pipeline promotes the arm into a real timer when the spell actually
	// lands; if it never lands (fizzle, interrupt, push, resist) the arm
	// expires via pendingArmTTL or StopExternal.
	// A Custom timer isn't one the spell-landed pipeline would ever create,
	// so parking it would just drop it: start it now like any other.
	if deferredRenderSpells[name] && cat != CategoryCustom {
		e.pendingArms[name] = &pendingArm{
			DisplayThresholdSecs: displayThresholdSecs,
			TimerAlerts:          alerts,
			BarColor:             barColor,
			Pinned:               pinned,
			CustomGroup:          customGroup,
			ArmedAt:              startedAt,
		}
		e.mu.Unlock()
		slog.Debug("timer-debug: pending arm stored for deferred-render spell",
			"name", name,
			"threshold_secs", displayThresholdSecs,
			"alerts_bytes", len(alerts),
		)
		return true
	}

	// If a same-spell-name timer was just created (typically by the
	// spell-landed pipeline firing on the same log line), don't add a second
	// row — but DO carry the trigger's per-spell metadata onto the existing
	// timer. Spell-landed alone has no way to know about user-configured
	// thresholds or fading-soon TTS; a trigger is the user's declaration of
	// "treat this spell specially," so the trigger wins on metadata while
	// the spell-landed timer wins on identity (target, accurate duration via
	// duration focuses).
	for existingKey, existing := range e.timers {
		if !sameSpellForDedup(existing, name, spellID) || time.Since(existing.CastAt) >= dedupGraceWindow {
			continue
		}
		// Don't merge into a DIFFERENT same-named spawn-id instance — see
		// the matching guard in onSpellLanded's absorb loop.
		if newID := parseKeyTargetID(key); newID != 0 {
			if existingID := parseKeyTargetID(existingKey); existingID != 0 && existingID != newID {
				continue
			}
		}
		if displayThresholdSecs > 0 {
			existing.DisplayThresholdSecs = displayThresholdSecs
		}
		if len(alerts) > 0 {
			existing.TimerAlerts = alerts
		}
		if barColor != "" {
			existing.BarColor = barColor
		}
		if pinned {
			existing.Pinned = true
		}
		if customGroup != "" {
			existing.CustomGroup = customGroup
		}
		snap := e.snapshot(time.Now())
		e.mu.Unlock()
		slog.Debug("timer-debug: trigger metadata merged onto existing timer",
			"name", name,
			"existing_target", existing.TargetName,
			"existing_age_ms", time.Since(existing.CastAt).Milliseconds(),
			"applied_threshold_secs", displayThresholdSecs,
			"applied_alerts_bytes", len(alerts),
		)
		e.hub.Broadcast(ws.Event{Type: WSEventTimers, Data: snap})
		return true
	}
	timer := &ActiveTimer{
		ID:                   key,
		SpellName:            name,
		SpellID:              spellID,
		TargetName:           targetName,
		Icon:                 resolvedIcon,
		Category:             cat,
		CastAt:               startedAt,
		StartsAt:             startedAt,
		ExpiresAt:            startedAt.Add(time.Duration(durationSecs * float64(time.Second))),
		DurationSeconds:      durationSecs,
		DisplayThresholdSecs: displayThresholdSecs,
		TargetIsCaster:       targetIsCaster,
		TimerAlerts:          alerts,
		BarColor:             barColor,
		Pinned:               pinned,
		CustomGroup:          customGroup,
		IsCharm:              isCharm,
		CasterCharacter:      caster,
		clearOnContext:       policy.clearOnContext,
	}
	if isCharm {
		e.noteCharmReplacedLocked(key)
	}
	e.timers[key] = timer
	snap := e.snapshot(time.Now())
	e.mu.Unlock()

	slog.Debug("timer-debug: external timer started (trigger-driven)",
		"name", name,
		"category", cat,
		"duration_secs", durationSecs,
		"active_timer_count", len(snap.Timers),
	)
	e.hub.Broadcast(ws.Event{Type: WSEventTimers, Data: snap})
	return true
}

// StopExternal removes any timer with this spell name, irrespective of
// target. Called by the trigger engine when a worn-off pattern fires; we
// match by name (not composite key) so a user-authored worn-off pattern
// also clears any spell-landed entries for the same buff.
//
// spellID, when > 0, additionally removes any timer carrying that SpellID
// even if its name differs — this clears merged timers where the spell-landed
// pipeline won identity under the DB name (e.g. "Speed of the Shissar") while
// the firing trigger used a combined pack name ("Speed of the Shissar/Brood").
// Without it, a haste buff that fades via "Your body slows." (the trigger's
// worn-off pattern, with no generic "...spell has worn off." line) would
// linger to natural expiry.
//
// Also clears any pendingArm for the spell — a resist of a deferred-render
// spell (e.g. mez) reaches us through the trigger's WornOffPattern, and
// without this the arm would linger until pendingArmTTL and could falsely
// promote a stale arm onto a later genuine cast.
func (e *Engine) StopExternal(name string, spellID int) {
	e.mu.Lock()
	delete(e.pendingArms, name)
	e.mu.Unlock()
	e.removeBySpellNameOrID(name, spellID)
}

// StopExternalOnLine is StopExternal for a worn-off pattern that matched line.
// A detrimental's spell_fades text ("Your blood cools.") prints only for the
// creature it fades from, so it ends the copy on the player and says nothing
// about the player's own cast of that spell still running on a mob.
func (e *Engine) StopExternalOnLine(name string, spellID int, line string) {
	if spellID > 0 && e.db != nil {
		s, err := e.db.GetSpell(spellID)
		if err == nil && s != nil && s.GoodEffect == 0 && s.SpellFades != "" && s.SpellFades == line {
			e.removeDetrimentalFromSelf(name, spellID)
			return
		}
	}
	e.StopExternal(name, spellID)
}

// removeDetrimentalFromSelf ends a spell's timers except detrimental rows
// bound to someone other than the player.
func (e *Engine) removeDetrimentalFromSelf(name string, spellID int) {
	self := normalizeNPCName(e.activePlayerName())
	e.removeMatchingTimers(func(t *ActiveTimer) bool {
		if t.SpellName != name && t.SpellID != spellID {
			return false
		}
		return !isDetrimentalCategory(t.Category) || t.TargetName == "" ||
			normalizeNPCName(t.TargetName) == self
	})
}

// hasPendingArm reports whether a trigger armed a deferred-render timer for
// spellName that hasn't aged out.
func (e *Engine) hasPendingArm(spellName string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.gcPendingArmsLocked(time.Now())
	_, ok := e.pendingArms[spellName]
	return ok
}

// gcPendingArmsLocked drops pending arms older than pendingArmTTL. Lazy
// GC: called from StartExternal and onSpellLanded so we don't need a
// dedicated ticker. Caller must hold e.mu.
func (e *Engine) gcPendingArmsLocked(now time.Time) {
	for name, arm := range e.pendingArms {
		if now.Sub(arm.ArmedAt) > pendingArmTTL {
			delete(e.pendingArms, name)
			slog.Debug("timer-debug: pending arm expired (no land within TTL)",
				"name", name,
				"age_ms", now.Sub(arm.ArmedAt).Milliseconds(),
			)
		}
	}
}

// ClearAll removes every active timer and broadcasts the resulting empty
// state. Used when the user globally disables the timer system.
func (e *Engine) ClearAll() {
	e.clearAll()
}

// ClearCategory removes active timers belonging to the given category group
// and broadcasts the resulting state. Accepted values:
//
//	"buff"        — only beneficial buffs
//	"detrimental" — debuffs, dots, mez, stuns
//	"all" / ""    — every active timer
func (e *Engine) ClearCategory(group string) {
	e.mu.Lock()
	removed := 0
	for name, t := range e.timers {
		if categoryMatchesGroup(t.Category, group) {
			delete(e.timers, name)
			removed++
		}
	}
	snap := e.snapshot(time.Now())
	e.mu.Unlock()

	if removed > 0 {
		e.hub.Broadcast(ws.Event{Type: WSEventTimers, Data: snap})
	}
}

// ClearTarget removes the detrimental timers on one mob, for when its
// debuffs vanished without a log line (a leash or evade reset clears them
// silently). It matches what the Filtered Timers current-target view shows:
// timers pinned to targetID, plus same-named timers pinned to no spawn. A
// targetID of 0 (no Zeal id) clears every same-named detrimental. Returns
// how many timers were removed.
func (e *Engine) ClearTarget(name string, targetID int) int {
	norm := normalizeNPCName(name)
	if norm == "" {
		return 0
	}
	e.mu.Lock()
	removed := 0
	for key, t := range e.timers {
		if !isDetrimentalCategory(t.Category) || normalizeNPCName(t.TargetName) != norm {
			continue
		}
		if id := parseKeyTargetID(key); targetID != 0 && id != 0 && id != targetID {
			continue
		}
		delete(e.timers, key)
		removed++
	}
	snap := e.snapshot(time.Now())
	e.mu.Unlock()

	if removed > 0 {
		e.hub.Broadcast(ws.Event{Type: WSEventTimers, Data: snap})
	}
	return removed
}

func categoryMatchesGroup(cat Category, group string) bool {
	switch group {
	case "", "all":
		return true
	case "buff":
		return cat == CategoryBuff
	case "detrimental":
		return cat == CategoryDebuff || cat == CategoryDot || cat == CategoryMez || cat == CategoryStun
	case "ch_chain":
		return cat == CategoryCHChain
	case "ch_chain_2":
		return cat == CategoryCHChain2
	case "custom":
		return cat == CategoryCustom
	}
	return false
}

// ── internal helpers ──────────────────────────────────────────────────────────

// singleTargetTypes holds the spells_new.targettype codes (EQMacEmu ST_*
// enum, see db/enums/spell.go) that name one specific recipient the caster
// chose, as opposed to a group/AE type that legitimately lands on several
// people from a single cast. ST_Self (6) is excluded since self-casts are
// already handled by the isSelfTarget branch before recentSelfCastMatches is
// ever consulted. ST_Pet (14) is excluded too: a pet spell (Burnout) lands on
// the caster's own pet whoever they have targeted, usually the mob the pet is
// fighting, so the cast-time target can't name its recipient.
var singleTargetTypes = map[int]bool{
	1:  true, // ST_TargetOptional
	5:  true, // ST_Target
	9:  true, // ST_Animal
	10: true, // ST_Undead
	11: true, // ST_Summoned
	16: true, // ST_Plant
	17: true, // ST_UberGiant
	18: true, // ST_UberDragon
}

// isSingleTargetSpellType reports whether targetType names one specific
// recipient, making it safe to check a landed instance's target against the
// caster's selected target at cast time.
func isSingleTargetSpellType(targetType int) bool {
	return singleTargetTypes[targetType]
}

// recentSelfCastMatches reports whether a landed instance of spellName on
// target plausibly came from the player's own recent cast. EQ's log never
// names the caster of a buff/detrimental landing on someone other than the
// player, so this can only ever be a heuristic:
//
//   - The spell name must match the most recent EventSpellCast and fall
//     within lastCastWindow of it — otherwise it's certainly not a match.
//   - For a single-target spell type, if the Zeal pipe reported a target at
//     cast time (lastCastTarget), the landed target must match it exactly.
//     This turns the check from a heuristic into an exact match whenever
//     pipe data is available, which is the common case that was previously
//     misattributing other players' casts of the same spell to the user.
//   - A single-target cast lands once: after one landing on someone else
//     was claimed (claimSingleTargetCast), the rest are someone else's.
//   - For group/AE spell types, or when no pipe target was recorded, target
//     can't be checked this way — one legitimate cast produces several
//     differently-targeted land lines (or the pipe is disconnected) — so the
//     name+window match stands on its own.
func (e *Engine) recentSelfCastMatches(spellName, target string, singleTarget bool) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.lastCastSpell != spellName || time.Since(e.lastCastAt) > lastCastWindow {
		return false
	}
	if singleTarget && e.lastCastClaimed {
		return false
	}
	if singleTarget && e.lastCastTarget != "" {
		return normalizeNPCName(e.lastCastTarget) == normalizeNPCName(target)
	}
	return true
}

// claimSingleTargetCast marks the last cast's one landing as taken (see
// lastCastClaimed).
func (e *Engine) claimSingleTargetCast(spellName string) {
	e.mu.Lock()
	if e.lastCastSpell == spellName {
		e.lastCastClaimed = true
	}
	e.mu.Unlock()
}

// onSpellLanded creates (or refreshes) a timer for a spell that just took
// effect. Resolves the spell name (disambiguating against lastCastSpell when
// the cast text is shared by multiple spells), the target (the active player
// for self-cast events), and the duration (with item/AA focus extensions).
func (e *Engine) onSpellLanded(landedAt time.Time, data logparser.SpellLandedData) {
	e.onSpellLandedSeq(landedAt, 0, data)
}

// onSpellLandedSeq is onSpellLanded for a live log line: seq is the line's
// sequence number, which looks up what the Zeal pipe's spell actions said
// about this land (see spell_actions.go). The packet's spell id settles an
// ambiguous land text, its source says whether the cast was ours, and its
// target id keys the timer to the spawn, ahead of the log heuristics.
func (e *Engine) onSpellLandedSeq(landedAt time.Time, seq uint64, data logparser.SpellLandedData) {
	e.noteSpellLandedForStrip(landedAt, data)
	corr := e.landCorrFor(seq)
	spellName := corr.spellName
	if spellName == "" {
		spellName = e.resolveLandedSpellName(data)
	}
	if spellName == "" {
		return
	}

	target := data.TargetName
	if data.Kind == logparser.SpellLandedKindYou {
		target = e.activePlayerName()
	}
	if target == "" {
		// Defensive — should be unreachable now activePlayerName falls back
		// to "You". Skip rather than create a key like "Spell@".
		return
	}

	// In triggers-only mode, the spell-landed pipeline still runs (so cast
	// disambiguation keeps populating lastCastSpell for any trigger that
	// keys off it) but does NOT create timer rows — only triggers/packs do.
	// The exception is a deferred-render spell (mez) a trigger armed: the
	// trigger asked for that timer, and this land is the only place it can
	// be created (StartExternal parks it as a pendingArm), so let it through.
	if e.trackingMode() == modeTriggersOnly && !e.hasPendingArm(spellName) {
		slog.Debug("timer-debug: spell-landed skipped (mode=triggers_only)",
			"spell", spellName, "target", target)
		return
	}

	active := e.activePlayerName()
	isSelfTarget := target == active || target == "You"

	// Test-only fast path: when there's no DB wired (engine_test.go's harness
	// constructs the engine without a *db.DB), apply the legacy non-detrim
	// scope filter directly so the existing scope tests keep exercising
	// drop/keep behaviour without needing a fixture database.
	if e.db == nil {
		switch e.trackingScope() {
		case scopeSelf:
			if !isSelfTarget {
				return
			}
		case scopeCastByMe:
			if !isSelfTarget {
				return
			}
		}
		// Without a DB we can't compute duration / icon / category — nothing
		// further to do.
		return
	}

	// Look up the spell so we know its category (buff vs detrimental) and
	// class table for the filters below. A combined ambiguous-group name (e.g.
	// "Speed of the Shissar/Brood") isn't itself a DB row — fetch the group's
	// representative spell for metadata while keeping the combined display name.
	var spell *db.Spell
	var err error
	if repID := ambiguousGroupRepID(spellName); repID > 0 {
		spell, err = e.db.GetSpell(repID)
	} else {
		spell, err = e.db.GetSpellByExactName(spellName)
	}
	if err != nil {
		slog.Warn("spelltimer: DB error looking up spell", "name", spellName, "err", err)
		return
	}
	if spell == nil {
		slog.Debug("timer-debug: landed spell not found in DB (no timer created)", "name", spellName)
		return
	}

	cat := categorize(spell)

	// A player's mount can glitch loose from its rider and become a
	// targetable NPC; debuffs landing on it aren't worth a timer.
	if cat != CategoryBuff && isMountName(target) {
		slog.Debug("timer-debug: detrimental on a mount skipped", "spell", spellName, "target", target)
		return
	}

	// Tracking scope filter, split by category:
	//
	// Buff category honours the user-configured scope directly:
	//   self        — drop everything not landing on the active player.
	//   cast_by_me  — keep self lands; otherwise require a recent local cast
	//                 of this spell name within lastCastWindow. EQ logs
	//                 don't record the caster of buffs landing on third
	//                 parties, so for single-target spells this is tightened
	//                 to an exact match against the Zeal pipe's reported
	//                 cast-time target (recentSelfCastMatches); group/AE
	//                 spells and pipe-less setups fall back to the coarser
	//                 name+window heuristic.
	//   anyone      — no filtering.
	//
	// Detrimental categories (debuff/dot/mez/stun) mostly can't honour
	// self/cast_by_me the same way a buff does — they land on an enemy, not
	// the player, so "self" would silently drop every Tashan/Asphyxiate/mez
	// the user casts without a carve-out. self and cast_by_me therefore both
	// collapse to the cast_by_me heuristic for detrimentals. anyone, though,
	// now mirrors the buff behaviour: no caster restriction, relying on the
	// class filter below to keep it from flooding the overlay with every
	// class's debuffs — this is what lets a raid enchanter with
	// scope=anyone + class filter watch every enchanter's mez/tash landing
	// on any mob, not just their own.
	//
	// Both self and cast_by_me keep every spell landing on the player, whoever
	// cast it. "Only show spells I cast" (onlyMyCasts) narrows that to the
	// player's own casts; see selfLandIsMine.
	selfMine := isSelfTarget && e.selfLandIsMine(corr, spellName, spell)
	// Asked once per land: claiming a single-target cast (below) changes
	// the answer for the next land.
	castByMe := e.castByMeFor(corr, spellName, target, spell)
	switch cat {
	case CategoryBuff:
		switch e.trackingScope() {
		case scopeSelf:
			if !isSelfTarget {
				slog.Debug("timer-debug: spell-landed skipped (scope=self, non-self target)",
					"spell", spellName, "target", target, "active", active)
				return
			}
		case scopeCastByMe:
			if !isSelfTarget {
				if !castByMe {
					slog.Debug("timer-debug: spell-landed skipped (scope=cast_by_me, no matching local cast)",
						"spell", spellName, "target", target)
					return
				}
			}
		}

	default:
		if e.trackingScope() != scopeAnyone && !isSelfTarget {
			if !castByMe {
				slog.Debug("timer-debug: detrimental spell-landed skipped (no matching local cast)",
					"spell", spellName, "target", target, "category", cat)
				return
			}
		}
	}
	if isSelfTarget && !selfMine && e.trackingScope() != scopeAnyone && e.onlyMyCasts() {
		slog.Debug("timer-debug: spell-landed skipped (only my casts, cast by someone else)",
			"spell", spellName, "target", target, "category", cat)
		return
	}

	// Optional class filter: drop buffs/detrimentals the player's class
	// can't cast. Applies after the scope check, to both categories, and
	// regardless of the scope value — under self/cast_by_me it's a no-op
	// (the spell is already the user's own, so it trivially passes), and
	// under anyone it's what keeps the overlay from filling with every
	// other class's spells. Item clickies the user triggered (all classes
	// 255, landing on the player) are exempt so Shield of the Eighth
	// (Coldain Insignia Ring) and friends still reach the buff overlay. The
	// isSelfTarget gate keeps OTHER players' clickies and NPC
	// self-buffs/recourses out of the overlay under scope=anyone — see
	// classFilterAllowsSpell. A clicky the player aimed at someone else
	// (Staff of the Serpent's Speed of the Shissar on a pet) counts as theirs
	// via castByMe. A recourse landing on the player is the exception to
	// "landed on me means mine": a shadow knight's Aura of Darkness Recourse
	// hits their whole group, so it counts only when the player cast the
	// parent spell.
	othersRecourse := isSelfTarget && !selfMine && e.db.RecourseParent(spell.ID) != ""
	if e.classFilterFn != nil {
		if enabled, classIdx := e.classFilterFn(); !classFilterAllowsSpell(spell, castByMe || (isSelfTarget && !othersRecourse), enabled, classIdx) {
			slog.Debug("timer-debug: spell-landed skipped (class filter)",
				"spell", spellName, "target", target, "category", cat, "class_idx", classIdx)
			return
		}
	}

	if castByMe && !isSelfTarget && isSingleTargetSpellType(spell.TargetType) {
		e.claimSingleTargetCast(spellName)
	}

	// Per-spell "hide" override (Settings > Overlays > Detrimental timer
	// alerts): the user doesn't want this detrimental on the overlay at all.
	if cat != CategoryBuff && e.hiddenDetrimFn != nil && e.hiddenDetrimFn(spellName) {
		slog.Debug("timer-debug: spell-landed skipped (hidden detrimental)",
			"spell", spellName, "target", target, "category", cat)
		return
	}

	durationTicks := SpellDurationTicks(spell, e.casterLevelFor(spell, castByMe, target, landedAt))
	if durationTicks <= 0 {
		slog.Debug("timer-debug: landed spell has zero duration (no timer created)",
			"name", spellName,
			"formula", spell.BuffDurationFormula,
			"buff_duration", spell.BuffDuration,
		)
		return
	}

	baseDurationSec := float64(durationTicks) * eqTickSeconds
	durationSeconds := playerIllusionFloor(spell,
		e.applyDurationModifiers(spell, baseDurationSec))
	if secs, ok := e.clickBuffOverride(spell, castByMe); ok {
		durationSeconds = secs
	}
	expiresAt := landedAt.Add(time.Duration(float64(time.Second) * durationSeconds))

	slog.Debug("timer-debug: duration computed",
		"spell", spellName,
		"formula", spell.BuffDurationFormula,
		"buff_duration_ticks", spell.BuffDuration,
		"computed_ticks", durationTicks,
		"base_seconds", baseDurationSec,
		"final_seconds", durationSeconds,
	)

	e.rememberStackSpell(spell)

	e.mu.Lock()
	// keyTargetTokenLocked appends a disambiguating spawn-id suffix to the
	// map key (never to the displayed TargetName) when this land can be
	// confidently attributed to the active character's own very recent
	// single-target cast — see its doc comment. This is what makes the
	// default "auto" tracking mode benefit from spawn-id disambiguation at
	// all: without it, two identically-named mobs the player personally
	// slowed collapse onto one untagged key here even when a trigger-driven
	// StartExternal call for the same land would have tagged it, and the
	// absorb loop below would then throw the tag away when it merges the
	// two. Self-cast targets (isSelfTarget) skip this — the player's own
	// name/"You" is already unique, nothing to disambiguate.
	key := timerKey(spellName, target)
	if !isSelfTarget {
		if tok := correlatedToken(corr, spell, target); tok != "" {
			key = timerKey(spellName, tok)
		} else {
			key = timerKey(spellName, e.keyTargetTokenLocked(spell, target, landedAt))
		}
	}
	if !isSelfTarget && isDetrimentalCategory(cat) && e.landedOnDeadLocked(key, target, landedAt) {
		e.mu.Unlock()
		slog.Debug("timer-debug: spell-landed skipped (target already dead)",
			"spell", spellName, "target", target, "key", key)
		return
	}
	timer := &ActiveTimer{
		ID:              key,
		SpellName:       spellName,
		SpellID:         spell.ID,
		Icon:            spell.NewIcon,
		TargetName:      target,
		Category:        cat,
		CastAt:          landedAt,
		StartsAt:        landedAt,
		ExpiresAt:       expiresAt,
		DurationSeconds: durationSeconds,
		IsCharm:         isCharmSpell(spell),
		CasterCharacter: active,
	}

	// Triggers fire BEFORE spell-landed in the tailer dispatch (raw lines
	// first, parsed events second), so a same-spell-name trigger may have
	// already created a target-less entry with user-configured threshold and
	// alerts. Graft that metadata onto the new (more specific, target-keyed)
	// timer and drop the old entry — otherwise the spell-landed timer ends
	// up with DisplayThresholdSecs=0 and the per-trigger override is lost.
	// This is the symmetric counterpart to the dedup in StartExternal.
	//
	// We also absorb a same-LAND orphan here: a trigger timer that fired on
	// the exact land line this spell resolved from, but under a different
	// name. The Enchanter pack's "Tashanian" trigger matches the generic
	// "<mob> glances nervously about." land text shared by the whole Tash line,
	// so casting Tashania (or any other Tash spell) spawns a phantom orphan
	// "Tashanian" timer alongside the pipeline's correct Tashania@target one.
	// The same thing happens for buffs sharing land text (see sameLandOrphan).
	// Keying on an identical land timestamp keeps this tight — two genuinely
	// different spells land on separate log lines (separate timestamps).
	for existingKey, existing := range e.timers {
		if existingKey == key {
			continue
		}
		// Only absorb a target-less orphan (the trigger twin) or a same-target
		// re-land. A same-named timer bound to a DIFFERENT non-empty target is a
		// separate recipient — AoE mez or a debuff cast on several mobs — and
		// must coexist as its own row, not be overwritten. Without this guard
		// the second mob's land deleted the first mob's timer, collapsing an
		// AoE mez to a single timer (the reported bug).
		//
		// A same-named DIFFERENT spawn-id instance is the same kind of
		// separate recipient, just disambiguated by id instead of by a
		// distinct target name (two same-named mobs both slowed by the
		// player — see keyTargetTokenLocked). Absorbing it here would throw
		// away exactly the tag onSpellLanded/StartExternal just attached,
		// re-collapsing the two instances onto one row.
		idConflict := parseKeyTargetID(key) != 0 && parseKeyTargetID(existingKey) != 0 &&
			parseKeyTargetID(key) != parseKeyTargetID(existingKey)
		sameSpell := !idConflict &&
			(existing.TargetName == "" || normalizeNPCName(existing.TargetName) == normalizeNPCName(target)) &&
			sameSpellForDedup(existing, spellName, spell.ID)
		// A same-second land on a namesake with a different spawn id is a
		// separate recipient too (an AE slow), not a same-land orphan.
		sameLand := !idConflict && sameLandOrphan(existing, target, landedAt, timer.Category)
		if !sameSpell && !sameLand {
			continue
		}
		if time.Since(existing.CastAt) >= twinGraceWindow(existing, spell, landedAt, sameSpell) {
			continue
		}
		if existing.DisplayThresholdSecs > 0 {
			timer.DisplayThresholdSecs = existing.DisplayThresholdSecs
		}
		// A trigger twin of this very spell whose duration isn't one the
		// spell's formula gives at any level was set on purpose by the
		// pack or user, e.g. a discipline, where spells_new's duration is
		// wrong (Duelist lasts 12s, the formula says 30s). Keep it.
		if sameSpell && existing.SpellID == spell.ID && existing.DurationSeconds > 0 &&
			existing.StartsAt.Equal(landedAt) && !isFormulaDuration(spell, existing.DurationSeconds) {
			timer.DurationSeconds = existing.DurationSeconds
			timer.ExpiresAt = existing.ExpiresAt
		}
		if len(existing.TimerAlerts) > 0 {
			timer.TimerAlerts = existing.TimerAlerts
		}
		if existing.BarColor != "" {
			timer.BarColor = existing.BarColor
		}
		if existing.Pinned {
			timer.Pinned = true
		}
		if existing.CustomGroup != "" {
			timer.CustomGroup = existing.CustomGroup
		}
		// No break: one land can leave two twins to absorb. Howl of Tashan's
		// pack trigger keys on the cast line (its own same-spell row) while
		// the broad Tashanian trigger fires on the shared land line (a
		// same-land orphan) — stopping at the first left the other on screen.
		delete(e.timers, existingKey)
	}
	// A buff recast on the same recipient replaces the old row no matter how
	// old it is or how it was keyed. The absorb loop above only merges rows
	// younger than dedupGraceWindow, so a refresh whose key differs (combined
	// "Resist Magic" vs "Group Resist Magic", an id-tagged vs untagged key)
	// would otherwise leave the previous timer running beside the new one.
	// Buffs only: same-named NPC debuffs and AoE mez rows must coexist.
	if timer.Category == CategoryBuff {
		for existingKey, existing := range e.timers {
			if existingKey == key || existing.Category != CategoryBuff {
				continue
			}
			if existing.TargetName == "" ||
				normalizeNPCName(existing.TargetName) != normalizeNPCName(target) ||
				!sameBuffFamily(existing, spellName, spell.ID) {
				continue
			}
			if existing.DisplayThresholdSecs > 0 && timer.DisplayThresholdSecs == 0 {
				timer.DisplayThresholdSecs = existing.DisplayThresholdSecs
			}
			if len(existing.TimerAlerts) > 0 && len(timer.TimerAlerts) == 0 {
				timer.TimerAlerts = existing.TimerAlerts
			}
			if existing.BarColor != "" && timer.BarColor == "" {
				timer.BarColor = existing.BarColor
			}
			if existing.Pinned {
				timer.Pinned = true
			}
			if existing.CustomGroup != "" && timer.CustomGroup == "" {
				timer.CustomGroup = existing.CustomGroup
			}
			delete(e.timers, existingKey)
		}
		// A different buff that this one overwrote on the same recipient is
		// gone in game (e.g. Tranquility replacing Koadic's Endless
		// Intellect) and EQ logs no worn-off line for it, so drop its timer
		// here. Otherwise it lingers on the overlay and Live Buffs adds both
		// buffs' stats together.
		for existingKey, existing := range e.timers {
			if existingKey == key || existing.Category != CategoryBuff ||
				existing.TargetName == "" ||
				normalizeNPCName(existing.TargetName) != normalizeNPCName(target) {
				continue
			}
			if buffOverwrites(spell, e.cachedStackSpell(existing.SpellID)) {
				slog.Debug("timer-debug: buff overwritten by stacking",
					"old", existing.SpellName, "new", spellName, "target", target)
				delete(e.timers, existingKey)
			}
		}
	}
	// Pending-arm promotion: for deferred-render spells (mez), the
	// trigger's metadata was stashed instead of creating a timer on
	// cast-begin. Graft it onto the new timer now. The arm is NOT consumed
	// here: an AoE mez lands on several mobs from one cast, and each land must
	// inherit the same threshold/alerts — deleting on the first land left the
	// other mobs' timers bare. The arm is cleared by StopExternal (worn-off /
	// resist) or aged out by pendingArmTTL; a genuine recast overwrites it with
	// a fresh timestamp, and any same-name re-graft carries identical metadata.
	e.gcPendingArmsLocked(time.Now())
	if arm, ok := e.pendingArms[spellName]; ok {
		if arm.DisplayThresholdSecs > 0 {
			timer.DisplayThresholdSecs = arm.DisplayThresholdSecs
		}
		if len(arm.TimerAlerts) > 0 {
			timer.TimerAlerts = arm.TimerAlerts
		}
		if arm.BarColor != "" {
			timer.BarColor = arm.BarColor
		}
		if arm.Pinned {
			timer.Pinned = true
		}
		if arm.CustomGroup != "" {
			timer.CustomGroup = arm.CustomGroup
		}
		slog.Debug("timer-debug: pending arm promoted to landed timer",
			"spell", spellName,
			"target", target,
			"arm_age_ms", time.Since(arm.ArmedAt).Milliseconds(),
		)
	}
	// Recasting on the same target replaces the timer (refresh). No dedup
	// against the same key is needed; with composite keys, recasts on the
	// SAME target replace cleanly and casts on DIFFERENT targets coexist.
	//
	// A detrimental landing again on the same untagged key seconds after the
	// last land is another same-named recipient of one cast (an AE mez on a
	// pack of identical adds), not a refresh: count it, so each worn-off
	// line takes one mob away instead of the first emptying the row.
	timer.landedAt = landedAt
	if prev := e.timers[key]; prev != nil && isDetrimentalCategory(timer.Category) &&
		parseKeyTargetID(key) == 0 && !prev.landedAt.IsZero() &&
		landedAt.Sub(prev.landedAt) <= sameCastLandWindow {
		timer.Instances = max(prev.Instances, 1) + 1
	}
	e.timers[key] = timer
	snap := e.snapshot(time.Now())
	e.mu.Unlock()

	slog.Debug("timer-debug: timer created from spell-landed",
		"spell", spellName,
		"target", target,
		"category", timer.Category,
		"duration_secs", durationSeconds,
		"active_timer_count", len(snap.Timers),
	)
	e.hub.Broadcast(ws.Event{Type: WSEventTimers, Data: snap})
}

// commonCandidateName returns the shared display name when every ambiguous
// land candidate resolves to the same name, or "" when the candidates name
// different spells (so the caller must still disambiguate by recent cast).
func commonCandidateName(cands []logparser.SpellLandedCandidate) string {
	if len(cands) == 0 {
		return ""
	}
	name := cands[0].SpellName
	for _, c := range cands[1:] {
		if c.SpellName != name {
			return ""
		}
	}
	return name
}

// ambiguousLandGroup collapses two or more differently-named spells that share
// identical land text — and so can't be told apart in the log without a
// disambiguating recent cast — into one combined display name. RepSpellID
// supplies category/duration/icon for the timer; the members are mechanically
// equivalent for timer purposes (same buff, same duration). Resolved only as a
// last resort in resolveLandedSpellName, so a self-cast of a specific member
// still shows that member's name via the recent-cast match above.
//
// Without this, an ambiguous self-land (e.g. another player's group Speed of
// the Brood landing on you) resolves to "" and the pipeline drops it, leaving
// only the Enchanter pack's target-less "Speed of the Shissar/Brood" trigger
// row. Resolving to the combined name lets the pipeline create a proper
// target-keyed timer that the pack trigger then dedups into.
type ambiguousLandGroup struct {
	displayName string
	repSpellID  int
	memberIDs   map[int]bool
}

// illusionCombinedName is the display name for an ambiguous illusion land that
// can't be pinned to a specific race (see candidatesAllIllusion). Kept out of
// the "Illusion: <race>" namespace on purpose so removeIllusionsForPlayer and
// callers can tell the collapsed timer apart from a resolved one.
const illusionCombinedName = "Illusion"

var ambiguousLandGroups = []ambiguousLandGroup{
	{
		// 1939 Speed of the Shissar (single) + 2895 Speed of the Brood (group)
		// — identical "...body pulses with the spirit of the Shissar." text.
		// 2692 Beta Shissar is a later quarm.db copy with the same text and
		// duration; without it the candidate set no longer matched exactly
		// and every unattributed land was dropped.
		displayName: "Speed of the Shissar/Brood",
		repSpellID:  1939,
		memberIDs:   map[int]bool{1939: true, 2692: true, 2895: true},
	},
	{
		// 64 Resist Magic, 72 Group Resist Magic, 964 Resistance to Magic,
		// 3242 Guard of Druzzil — all four share the identical "<Name> is
		// resistant to magic." land text. A group cast lands once per member
		// in quick succession, and any OTHER cast the player makes in that
		// same window (a heal between land lines, say) overwrites the single
		// lastCastSpell scalar the primary disambiguation relies on — which
		// otherwise drops the later members' land lines entirely instead of
		// refreshing their timer. Falling back to the combined name here
		// means a refresh still happens rather than silently vanishing; note
		// the four differ in duration (360/360/720/500), so a fallback land
		// can undercount for 964/3242 until a recast puts it through the
		// precise recent-cast path again. repSpellID picks Group Resist
		// Magic since it's the overwhelmingly common raid-group member.
		displayName: "Resist Magic",
		repSpellID:  72,
		memberIDs:   map[int]bool{64: true, 72: true, 964: true, 3242: true},
	},
	{
		// Every "Illusion: <race>", "Minor Illusion", and illusion-clicky buff
		// (Cloak of Khala Dun, Form of Protection, ...) shares the exact land
		// text "You feel different." and "<name>'s image shimmers.", so a land
		// with no disambiguating recent local cast can't name the race. This
		// group is matched via candidatesAllIllusion (a SPA-58 DB check), NOT
		// the exact memberID-set path — the illusion family is large and grows
		// with quarm.db updates, so an exhaustive list would rot. memberIDs is
		// left nil; only repSpellID (category/duration/icon metadata) and
		// displayName are used. Every illusion is 360 ticks / formula 3, so the
		// generic timer's countdown is still accurate.
		displayName: illusionCombinedName,
		repSpellID:  582, // Illusion: Human — a plain 360-tick / formula-3 illusion
		memberIDs:   nil,
	},
}

// landGroupIndex returns the index in ambiguousLandGroups of the group that a
// timer named name / carrying spell id belongs to (by combined display name or
// member spell id), or -1. Illusion has no member list, so it only matches by
// its combined display name.
func landGroupIndex(name string, id int) int {
	for i := range ambiguousLandGroups {
		g := &ambiguousLandGroups[i]
		if g.displayName == name || (id > 0 && g.memberIDs[id]) {
			return i
		}
	}
	return -1
}

// sameBuffFamily reports whether an existing timer is the same buff as an
// incoming (name, spellID): the same spell (sameSpellForDedup), or two names
// from one ambiguousLandGroups entry — e.g. "Resist Magic" (the combined name
// another caster's group cast resolves to) and "Group Resist Magic" (your own
// cast). They are one buff on one recipient, so a refresh must replace it.
func sameBuffFamily(existing *ActiveTimer, name string, spellID int) bool {
	if sameSpellForDedup(existing, name, spellID) {
		return true
	}
	a := landGroupIndex(existing.SpellName, existing.SpellID)
	return a >= 0 && a == landGroupIndex(name, spellID)
}

// matchAmbiguousLandGroup returns the group whose members are EXACTLY the
// candidate set (every candidate is a member and every member is present), or
// nil. The exact-match requirement keeps an unrelated set of shared-text spells
// from being mislabeled as this group.
func matchAmbiguousLandGroup(cands []logparser.SpellLandedCandidate) *ambiguousLandGroup {
	for i := range ambiguousLandGroups {
		g := &ambiguousLandGroups[i]
		if len(cands) != len(g.memberIDs) {
			continue
		}
		all := true
		for _, c := range cands {
			if !g.memberIDs[c.SpellID] {
				all = false
				break
			}
		}
		if all {
			return g
		}
	}
	return nil
}

// ambiguousGroupRepID returns the representative DB spell ID for a combined
// group display name (so onSpellLanded can fetch metadata for a name that isn't
// itself a real spell row), or 0 when name is an ordinary spell.
func ambiguousGroupRepID(name string) int {
	for i := range ambiguousLandGroups {
		if ambiguousLandGroups[i].displayName == name {
			return ambiguousLandGroups[i].repSpellID
		}
	}
	return 0
}

// resolveLandedSpellName returns the canonical spell name for a landed event,
// disambiguating ambiguous matches (multiple spells share the same cast text)
// against the most recently observed cast. Returns "" if the event is
// ambiguous and no recent cast points at any candidate.
func (e *Engine) resolveLandedSpellName(data logparser.SpellLandedData) string {
	if data.SpellName != "" {
		return data.SpellName
	}
	if len(data.Candidates) == 0 {
		return ""
	}
	// If every candidate carries the same display name (e.g. the two
	// "Fungal Regrowth" rows that differ only by spell ID), the *name* is
	// unambiguous even though the ID isn't — return it without needing a
	// recent cast. This rescues instant item clickies whose shared land text
	// maps onto same-named spell rows and which emit no "You begin casting"
	// line to disambiguate against.
	if name := commonCandidateName(data.Candidates); name != "" {
		return name
	}
	e.mu.Lock()
	lastSpell := e.lastCastSpell
	lastAge := time.Since(e.lastCastAt)
	e.mu.Unlock()

	if lastSpell != "" && lastAge <= lastCastWindow {
		for _, c := range data.Candidates {
			if c.SpellName == lastSpell {
				return c.SpellName
			}
		}
		slog.Debug("timer-debug: ambiguous spell-landed; recent cast doesn't match any candidate",
			"last_spell", lastSpell,
			"candidates", len(data.Candidates),
		)
	}

	// Last resort: an ambiguous SELF-land with no disambiguating recent cast
	// is, by construction, an instant item clicky (a player-cast spell would
	// have logged "You begin casting"). The real spell must therefore be one
	// an item can actually produce. If exactly one candidate is item-produced,
	// resolve to it — this rescues collisions like "Shield of the Eighth"
	// (Coldain ring clicky) sharing cast text with the item-less, never-
	// triggerable "Shield of the Ring".
	//
	// This is gated to self-lands: soleClickableCandidate tie-breaks on
	// clickies the ACTIVE character carries, which says nothing about what
	// somebody else cast. Running it on a cast_on_other land made every other
	// player's illusion ("<name>'s image shimmers.") resolve to whatever lone
	// illusion clicky the local player happened to carry (e.g. a Mask of
	// Deception → "Illusion: Dark Elf"), regardless of the real form.
	if data.Kind != logparser.SpellLandedKindOther {
		if name := e.soleClickableCandidate(data.Candidates); name != "" {
			slog.Debug("timer-debug: ambiguous spell-landed resolved to sole item-clicky candidate",
				"spell", name,
				"candidates", len(data.Candidates),
			)
			return name
		}
	}

	// Every candidate is an illusion (SPA 58) — the "Illusion: <race>" /
	// "Minor Illusion" / illusion-clicky family shares "You feel different."
	// and "<name>'s image shimmers." verbatim, so a land with no recent
	// disambiguating cast can't name the race. Collapse to a generic
	// "Illusion" timer rather than drop it or mislabel it; every illusion
	// shares 360-tick / formula-3 duration so the countdown stays accurate.
	if e.candidatesAllIllusion(data.Candidates) {
		slog.Debug("timer-debug: ambiguous spell-landed resolved to combined Illusion name",
			"candidates", len(data.Candidates),
			"kind", data.Kind,
		)
		return illusionCombinedName
	}

	// Known display-equivalent group (e.g. Speed of the Shissar/Brood): the
	// members are indistinguishable in the log and mechanically identical, so
	// rather than dropping the land, resolve to the combined name. The timer
	// still gets a target (you, for a self-land) and the pack trigger dedups
	// into it by SpellID.
	if g := matchAmbiguousLandGroup(data.Candidates); g != nil {
		slog.Debug("timer-debug: ambiguous spell-landed resolved to combined group name",
			"spell", g.displayName,
			"candidates", len(data.Candidates),
		)
		return g.displayName
	}

	// Someone else's detrimental whose land text is shared by a spell line
	// (the Tash line's "glances nervously about.", Ro's "outline of cold
	// flame."): if every player-castable candidate lasts the same, the
	// countdown is right whichever one landed, so time it as the
	// highest-level one (the likeliest at raid level) instead of dropping it.
	// Families whose ranks last differently (Malo, the "yawns." slows) stay
	// dropped: any pick would show the wrong time.
	if data.Kind == logparser.SpellLandedKindOther {
		if name := e.sameDurationFamilyName(data.Candidates); name != "" {
			slog.Debug("timer-debug: ambiguous spell-landed resolved to same-duration family",
				"spell", name,
				"candidates", len(data.Candidates),
			)
			return name
		}
	}

	slog.Debug("timer-debug: ambiguous spell-landed with no recent cast — skipping",
		"candidates", len(data.Candidates),
		"last_cast_age_ms", lastAge.Milliseconds(),
	)
	return ""
}

// soleClickableCandidate returns the unique candidate name produced by an item
// click/proc effect, or "" when zero or more than one candidate is item-
// produced (so the caller can't safely disambiguate). The clickable-spell set
// is loaded from the DB once and cached.
func (e *Engine) soleClickableCandidate(cands []logparser.SpellLandedCandidate) string {
	clickable := e.clickableIDs()
	if clickable == nil {
		return ""
	}
	var clicky []logparser.SpellLandedCandidate
	for _, c := range cands {
		if clickable[c.SpellID] {
			clicky = append(clicky, c)
		}
	}
	if len(clicky) == 1 {
		return clicky[0].SpellName
	}
	// More than one clicky shares this land text (e.g. the five "Your eyes
	// tingle." clickies). Break the tie with what the player actually carries:
	// if exactly one of these clickies comes from an item in their inventory,
	// that's the one that fired.
	if len(clicky) > 1 {
		if owned := e.ownedClickyIDs(); len(owned) > 0 {
			var name string
			n := 0
			for _, c := range clicky {
				if owned[c.SpellID] {
					n++
					name = c.SpellName
				}
			}
			if n == 1 {
				return name
			}
		}
	}
	return ""
}

// ownedClickyIDs returns the set of clicky spell IDs produced by items the
// active character currently carries, used to disambiguate land text shared by
// several clickies. Empty when inventory is unknown. Cached until
// RefreshModifiers fires (inventory/character change).
func (e *Engine) ownedClickyIDs() map[int]bool {
	if e.ownedItemsFn == nil || e.db == nil {
		return nil
	}
	e.ownedMu.Lock()
	defer e.ownedMu.Unlock()
	if e.ownedClickyLoaded {
		return e.ownedClickySpellIDs
	}
	e.ownedClickyLoaded = true
	items := e.ownedItemsFn()
	if len(items) == 0 {
		return nil
	}
	ids, err := e.db.ClickEffectSpellIDsForItems(items)
	if err != nil {
		slog.Warn("timer-debug: failed to load owned clicky spell IDs", "err", err)
		return nil
	}
	e.ownedClickySpellIDs = ids
	return ids
}

// clickableIDs returns the cached set of item-produced spell IDs, loading it
// from the DB on first call. Returns nil if the DB is unavailable or the load
// fails (callers treat nil as "can't disambiguate").
func (e *Engine) clickableIDs() map[int]bool {
	e.clickableMu.Lock()
	defer e.clickableMu.Unlock()
	if e.clickableLoaded {
		return e.clickableSpellIDs
	}
	e.clickableLoaded = true
	if e.db == nil {
		return nil
	}
	ids, err := e.db.InstantEffectSpellIDs()
	if err != nil {
		slog.Warn("timer-debug: failed to load clickable spell IDs", "err", err)
		return nil
	}
	e.clickableSpellIDs = ids
	return ids
}

// illusionIDs returns the cached set of spell IDs carrying SPA 58 (Illusion),
// loading it from the DB on first call. Returns nil if the DB is unavailable
// or the load fails.
func (e *Engine) illusionIDs() map[int]bool {
	e.illusionMu.Lock()
	defer e.illusionMu.Unlock()
	if e.illusionLoaded {
		return e.illusionSpellIDs
	}
	e.illusionLoaded = true
	if e.db == nil {
		return nil
	}
	ids, err := e.db.IllusionSpellIDs()
	if err != nil {
		slog.Warn("timer-debug: failed to load illusion spell IDs", "err", err)
		return nil
	}
	e.illusionSpellIDs = ids
	return ids
}

// candidatesAllIllusion reports whether every ambiguous land candidate is an
// illusion spell (SPA 58). The exact land text "You feel different." /
// "<name>'s image shimmers." is shared only by the illusion family, so when
// this holds the collision is definitely some illusion and can be collapsed
// to one generic timer. Needs at least two candidates (a unique match is
// already resolved) and a loaded illusion set.
func (e *Engine) candidatesAllIllusion(cands []logparser.SpellLandedCandidate) bool {
	if len(cands) < 2 {
		return false
	}
	ids := e.illusionIDs()
	if len(ids) == 0 {
		return false
	}
	for _, c := range cands {
		if !ids[c.SpellID] {
			return false
		}
	}
	return true
}

// sameDurationFamilyName returns the highest-level player-castable candidate
// of an ambiguous detrimental land when every player-castable candidate has
// the same duration and duration formula (or only one is player-castable),
// or "" otherwise. NPC-only rows
// (no class can cast them) are ignored: they can't be what a raid member
// landed, and they'd otherwise break ties like the "yawns." line's.
func (e *Engine) sameDurationFamilyName(cands []logparser.SpellLandedCandidate) string {
	if e.db == nil || len(cands) < 2 {
		return ""
	}
	best, bestLevel := "", 0
	var dur, formula int
	seen := 0
	for _, c := range cands {
		sp, err := e.db.GetSpell(c.SpellID)
		if err != nil || sp == nil {
			return ""
		}
		minLevel := 255
		for _, lvl := range sp.ClassLevels {
			if lvl > 0 && lvl < minLevel {
				minLevel = lvl
			}
		}
		if minLevel == 255 {
			continue
		}
		if sp.GoodEffect != 0 || sp.BuffDuration <= 0 {
			return ""
		}
		if seen > 0 && (sp.BuffDuration != dur || sp.BuffDurationFormula != formula) {
			return ""
		}
		dur, formula = sp.BuffDuration, sp.BuffDurationFormula
		seen++
		if minLevel > bestLevel {
			best, bestLevel = sp.Name, minLevel
		}
	}
	if seen == 0 {
		return ""
	}
	return best
}

// RemoveByID removes a single timer by its composite key (the ID field
// the frontend sees on each timer row). Used by the per-row dismiss
// button. Returns true if a timer was removed.
func (e *Engine) RemoveByID(id string) bool {
	if id == "" {
		return false
	}
	e.mu.Lock()
	_, had := e.timers[id]
	if had {
		delete(e.timers, id)
	}
	snap := e.snapshot(time.Now())
	e.mu.Unlock()

	if had {
		e.hub.Broadcast(ws.Event{Type: WSEventTimers, Data: snap})
	}
	return had
}

// removeTimer deletes a single timer by its composite key and broadcasts.
// No-op if the key isn't present. With the keep-expired option on, a worn-off
// signal doesn't drop the row — it flips the timer to overdue (expires now) so
// it lingers as a "needs refresh" reminder until recast or manually dismissed.
func (e *Engine) removeTimer(key string) {
	now := time.Now()
	keep := e.keepExpired()
	e.mu.Lock()
	t, had := e.timers[key]
	if had {
		if keep {
			if t.ExpiresAt.After(now) {
				t.ExpiresAt = now
			}
		} else {
			delete(e.timers, key)
		}
	}
	snap := e.snapshot(now)
	e.mu.Unlock()

	if had {
		e.hub.Broadcast(ws.Event{Type: WSEventTimers, Data: snap})
	}
}

// removeSelfTimers deletes every timer targeting the active player on their own
// death. It matches BOTH the resolved character name and the literal "You"
// placeholder: timers created before the character context is available (early
// startup) carry TargetName "You", while later ones carry the real name, and a
// plain name match would leave the "You" ones lingering on the overlay after
// death. Timers on other players / mobs are left untouched.
func (e *Engine) removeSelfTimers() {
	active := e.activePlayerName()
	e.mu.Lock()
	removed := 0
	for k, t := range e.timers {
		if t.TargetName == active || t.TargetName == "You" {
			delete(e.timers, k)
			removed++
		}
	}
	snap := e.snapshot(time.Now())
	e.mu.Unlock()

	if removed > 0 {
		slog.Debug("timer-debug: removed self timers on death", "active", active, "removed", removed)
		e.hub.Broadcast(ws.Event{Type: WSEventTimers, Data: snap})
	}
}

// removeOnKill is the EventKill cleanup path: drop timers bound to the
// killed mob (exact TargetName match) AND drop any orphan target-less
// detrimental timers.
//
// Triggers (StartExternal) usually bind a real TargetName now — the trigger
// engine fills it from the trigger's own capture group when configured, or
// falls back to the inferred combat target (see trigger.Engine.fire) — but
// neither source is guaranteed: a literal-name trigger with no live target
// selected still creates a target-less timer, as does the spell-landed
// pipeline's own dedup gap when it doesn't fire on the same line (stale
// cast_on_other DB text, or the cast-by-me gate). An exact target match
// alone would never clear those because TargetName is empty.
//
// Orphan sweeping is therefore a safety net, not the primary path: EVERY
// target-less detrimental is dropped on ANY kill in the zone/raid, whether
// or not it has anything to do with the mob that just died (an add, a pet,
// a groupmate's kill). That's a real cost — see the "death causing timers
// to be removed" report where an unrelated Eye/pet kill wiped a boss debuff
// timer — so the fire()-side fallback above should be the thing that keeps
// this path from firing in the common case. Buffs are left alone
// regardless — a target-less buff is usually a self-buff or a raid-wide
// effect that survives a single mob's death.
//
// Charm handling. A charmed pet is a living ally the player keeps fighting
// WITH, so killing the mob it's tanking must not drop the charm timer — and
// EQ writes NO "Your charm spell has worn off." line when a charmed pet is
// killed under the player's control, so EventCharmBroken can't be relied on
// for pet death either. Charm timers are therefore excluded from the orphan
// sweep AND from the name match on a log-driven kill (viaCorpseTarget ==
// false): a groupmate's kill, an add, or the mob the pet is tanking all
// produce a kill line naming only a string that's indistinguishable from the
// pet's own name (EQ logs carry no spawn id). Such a timer clears via
// EventCharmBroken (charm expiry / resist break / manual /pet), its own
// duration expiry, or the corpse-target signal below.
//
// The Zeal corpse-target path (viaCorpseTarget == true) DOES clear a matching
// charm timer: the pipe only reports a corpse when the player had that exact
// mob selected as it died — i.e. deliberately killed their own charmed pet —
// which is positive evidence, not a same-name guess.
//
// Spawn-id disambiguation. keyTargetTokenLocked may have tagged a timer's map
// key with the spawn id of the specific mob a landed spell or trigger firing
// could be confidently attributed to (see its doc comment) — e.g. two
// identically-named mobs both slowed by the player get independent keys
// "Slow@a bloodguard#id:100" and "Slow@a bloodguard#id:200".
//
// A TAGGED timer is identified ONLY by an exact spawn-id match — never by
// name alone, regardless of trust. trustPipeTargetID licenses computing
// knownDeadID from e.lastPipeTargetID (via settledPipeTargetIDLocked, which
// also requires the name and id to have settled together — see
// pipeTargetSettle) as "the spawn id of the mob that just died": true for
// the corpse-target signal (the player had that exact mob selected as it
// died) and for a self-kill log line ("You have slain X!", Killer == "You"
// — the active character's own target). It's meaningless for a kill
// credited to someone else or reported with no killer at all, since
// lastPipeTargetID only ever reflects the local player's own target — for
// those, knownDeadID stays 0 and a tagged timer is left alone here
// entirely, whether or not it happens to share the dead mob's name.
//
// An earlier version of this fix (789d1b33) still matched a tagged timer by
// name whenever knownDeadID was 0 (only skipping it on an explicit id
// MISMATCH), which meant an untrusted kill — the overwhelmingly common case
// for a group's slow, since the tank or DPS usually lands the killing blow,
// not the slower — wiped every same-named tagged instance exactly as before
// that fix, reported again by Grimrose/SoS against v0.23.0. Now, when
// knownDeadID is 0 and at least one tagged timer shares the kill's
// normalized name, that's genuinely ambiguous evidence: this function
// leaves those timers untouched and queues a pendingKill for
// resolvePendingKillsLocked to settle after killEvidenceGrace, flagging
// MaybeDead (never deleting) rather than guessing which instance died — see
// ActiveTimer.MaybeDead.
//
// An UNTAGGED timer (no self-cast could be confidently attributed, or it
// predates this feature) still falls back to the original name-only match
// exactly as before, including the charm exemption on a log-driven kill.
// The underlying limitation — a same-name kill credited to someone else
// carries no id evidence for that timer at all — is unchanged; see
// LIMITATIONS.md §1.3.
func (e *Engine) removeOnKill(target string, viaCorpseTarget bool, trustPipeTargetID bool) {
	if target == "" {
		return
	}
	normTarget := normalizeNPCName(target)
	now := time.Now()
	// The pet name is read before taking e.mu: the pet tracker's own lock
	// is held while it calls back into the engine (ActiveCharm).
	e.mu.Lock()
	petNameFn := e.petNameFn
	e.mu.Unlock()
	petIsNamesake := false
	if petNameFn != nil && !viaCorpseTarget {
		petIsNamesake = normalizeNPCName(petNameFn()) == normTarget
	}
	e.mu.Lock()
	knownDeadID := 0
	if trustPipeTargetID {
		knownDeadID = e.settledPipeTargetIDLocked(now)
	}
	removed := 0
	taggedSurvivor := false
	for k, t := range e.timers {
		keyID := parseKeyTargetID(k)
		var match bool
		if keyID != 0 {
			// Tagged: only exact spawn-id evidence identifies this as the
			// mob that died — see the doc comment above. No IsCharm gate
			// needed here: an exact id match against a trusted source
			// (self-kill or corpse-target) is stronger evidence than the
			// untagged branch's viaCorpseTarget requirement exists to
			// approximate with name alone.
			match = !t.Stacked && knownDeadID != 0 && keyID == knownDeadID
		} else {
			// Stacked timers are exempt from the target match: the tailer
			// delivers raw log lines before parsed events (see
			// logparser.Tailer.deliver), so a respawn trigger firing on
			// "You have slain Foo!" creates its stacked timer a moment
			// before this same kill's EventKill reaches
			// removeOnKill("Foo") — which would otherwise delete the very
			// row it just captured a target name for. Charm timers only
			// match on the corpse-target signal, never a log-driven kill —
			// a same-named mob dying elsewhere must not drop the pet's
			// timer (see the doc comment above removeOnKill).
			match = !t.Stacked && normalizeNPCName(t.TargetName) == normTarget &&
				(!t.IsCharm || viaCorpseTarget)
			// The player's pet shares the dead mob's name and is still up.
			// A buff under that name is the pet's (players don't buff the
			// enemies), so a namesake's death leaves it alone. Debuffs can't
			// be told apart and still clear.
			if match && petIsNamesake && t.Category == CategoryBuff {
				match = false
			}
		}
		orphan := t.TargetName == "" && isDetrimentalCategory(t.Category) && !t.IsCharm
		// One of several same-named mobs on an AE row died; the rest are
		// still affected.
		if match && keyID == 0 && t.Instances > 1 {
			t.Instances--
			removed++
			continue
		}
		if match || orphan {
			delete(e.timers, k)
			removed++
			continue
		}
		if keyID != 0 && isDetrimentalCategory(t.Category) && normalizeNPCName(t.TargetName) == normTarget {
			taggedSurvivor = true
		}
	}
	if knownDeadID == 0 && taggedSurvivor {
		e.pendingKills = append(e.pendingKills, pendingKill{name: normTarget, at: now})
	}
	snap := e.snapshot(now)
	e.mu.Unlock()

	if removed > 0 {
		slog.Debug("timer-debug: removed timers on kill", "target", target, "removed", removed, "known_dead_id", knownDeadID)
		e.hub.Broadcast(ws.Event{Type: WSEventTimers, Data: snap})
	} else {
		slog.Debug("timer-debug: kill matched no timers for immediate removal",
			"target", target,
			"normalized", normTarget,
			"known_dead_id", knownDeadID,
			"queued_ambiguous", knownDeadID == 0 && taggedSurvivor)
	}
}

// removeFadedDetrimental handles "Your X spell has worn off." for a
// detrimental the active character cast on a mob. EQ names no target, so:
// spawn-id-tagged instances (the player's own casts, or any caster's on a
// named mob, where the player's own cast shares the key — see
// keyTargetTokenLocked) are preferred over untagged ones, which may belong
// to another caster under the "anyone" scope; among those, the
// soonest-expiring instance is dropped — exact for a natural expiry, a
// best guess for an early mez break with several mobs mezzed at once.
//
// An instance that still had stripMinRemaining to go is also offered to the
// dispel detector (see strip.go) as a possible strip.
// sameCastLandWindow is how far apart two lands of one AE cast can print.
// EQ prints every recipient's land line within the same second or two.
const sameCastLandWindow = 3 * time.Second

func (e *Engine) removeFadedDetrimental(spellName string, at time.Time) {
	self := normalizeNPCName(e.activePlayerName())
	e.mu.Lock()
	var best string
	var bestExp time.Time
	bestTagged := false
	for k, t := range e.timers {
		if t.Stacked || t.IsCharm || !isDetrimentalCategory(t.Category) ||
			!strings.EqualFold(t.SpellName, spellName) ||
			normalizeNPCName(t.TargetName) == self {
			continue
		}
		tagged := parseKeyTargetID(k) != 0
		if best != "" && bestTagged && !tagged {
			continue
		}
		if best == "" || (tagged && !bestTagged) || t.ExpiresAt.Before(bestExp) {
			best, bestExp, bestTagged = k, t.ExpiresAt, tagged
		}
	}
	// A row standing for several same-named mobs from one AE cast loses one
	// of them; the others are still affected.
	if best != "" && e.timers[best].Instances > 1 {
		e.timers[best].Instances--
		snap := e.snapshot(time.Now())
		e.mu.Unlock()
		e.hub.Broadcast(ws.Event{Type: WSEventTimers, Data: snap})
		return
	}
	var strips []StripEvent
	if best != "" {
		if t := e.timers[best]; t.ExpiresAt.Sub(at) >= stripMinRemaining {
			strips = e.noteEarlyFadeLocked(t, at)
		}
	}
	e.mu.Unlock()
	if best == "" {
		slog.Debug("timer-debug: worn-off matched no detrimental timer", "spell", spellName)
		return
	}
	e.removeTimer(best)
	e.emitStrips(strips)
}

// resolvePendingKillsLocked settles the ambiguous-kill queue removeOnKill
// populates when it can't confirm an exact dead spawn id: a kill credited
// to someone other than the active character, or a corpse/self-kill whose
// target name and id hadn't settled together yet. Called once per second
// from pruneExpired.
//
// A pendingKill sits for killEvidenceGrace to give exact spawn-id evidence
// (a slightly-delayed corpse-target settle, most commonly) a chance to
// arrive and resolve it precisely — removeOnKill deletes the matching
// tagged timer outright the moment that happens, which naturally drops it
// out of the scan below. If the grace period elapses with a same-named
// tagged timer still present, it's flagged MaybeDead ("a same-named mob
// died; this might be the one" — see ActiveTimer.MaybeDead) UNLESS the pipe
// has positively seen that exact spawn id alive at or after
// aliveGraceBeforeKill before the kill (aliveSeenIDs — see
// observeAliveLocked), meaning the player was watching that specific
// instance around the time of the kill and it wasn't the one that died.
//
// A pendingKill with no matching tagged timer left at all — already
// resolved some other way, expired, or dismissed — is dropped without ever
// flagging anything; this is also what keeps the queue from growing
// unbounded, no separate age cap needed. Caller must hold e.mu.
func (e *Engine) resolvePendingKillsLocked(now time.Time) {
	if len(e.pendingKills) == 0 {
		return
	}
	kept := e.pendingKills[:0]
	for _, pk := range e.pendingKills {
		if e.pipeDeathNearLocked(pk.name, pk.at) {
			// The pipe reported this death by spawn id, so HandlePipeDeath
			// already removed exactly the right timer and the same-named
			// survivors are known to be alive.
			continue
		}
		anyTagged := false
		settle := now.Sub(pk.at) >= killEvidenceGrace
		for k, t := range e.timers {
			id := parseKeyTargetID(k)
			if id == 0 || normalizeNPCName(t.TargetName) != pk.name {
				continue
			}
			anyTagged = true
			if !settle || t.MaybeDead {
				continue
			}
			if seenAt, ok := e.aliveSeenIDs[id]; ok && !seenAt.Before(pk.at.Add(-aliveGraceBeforeKill)) {
				continue
			}
			t.MaybeDead = true
			slog.Debug("timer-debug: flagged possible death on ambiguous kill",
				"target", pk.name, "spawn_id", id, "key", k)
		}
		if anyTagged {
			kept = append(kept, pk)
		}
	}
	e.pendingKills = kept
}

// deadIDLocked reports whether the pipe reported id dead within deadIDTTL
// and the player hasn't seen it alive since. Caller must hold e.mu.
func (e *Engine) deadIDLocked(id int) bool {
	at, ok := e.deadIDs[id]
	return ok && time.Since(at) <= deadIDTTL
}

// landedOnDeadLocked reports whether a detrimental that landed at landedAt
// (the log line's second) went onto a mob the pipe has since reported dead:
// a tagged key by its exact spawn id; an untagged one only for a named mob
// (one live spawn at a time) that the pipe saw die at or after that second.
// A generic "a gnoll" can't be told from its namesakes, so it's left alone.
// Caller must hold e.mu.
func (e *Engine) landedOnDeadLocked(key, target string, landedAt time.Time) bool {
	if id := parseKeyTargetID(key); id != 0 {
		return e.deadIDLocked(id)
	}
	if isGenericNPCName(target) {
		return false
	}
	norm := normalizeNPCName(target)
	for _, d := range e.pipeDeaths {
		if d.name == norm && !d.at.Before(landedAt.Truncate(time.Second)) {
			return true
		}
	}
	return false
}

// HandlePipeDeath handles a Zeal pipe death event: the server tells every
// client in the zone about every death, so unlike the log's "has been
// slain" lines — which, in a large raid, only show up for a fraction of the
// kills (54 lines for ~150 deaths in one measured Crypt of Decay session) —
// this reaches every timer bound to a mob that died.
//
// A spawn-id-tagged timer is removed only on an exact id match, so a
// same-named mob dying elsewhere leaves it alone. An untagged timer falls
// back to the same name match removeOnKill uses for a log kill (charm
// excepted, for the same reason). Unlike removeOnKill there is no orphan
// sweep of target-less detrimentals: deaths arrive for every mob in the
// zone, and wiping those on each one would make the sweep's known
// collateral (an unrelated add clearing a boss debuff) constant.
func (e *Engine) HandlePipeDeath(spawnID int, name string) {
	if spawnID <= 0 {
		return
	}
	norm := normalizeNPCName(name)
	now := time.Now()
	e.mu.Lock()
	removed := 0
	for k, t := range e.timers {
		if t.Stacked {
			continue
		}
		var match bool
		if id := parseKeyTargetID(k); id != 0 {
			match = id == spawnID
		} else {
			match = norm != "" && !t.IsCharm && normalizeNPCName(t.TargetName) == norm
		}
		if match {
			delete(e.timers, k)
			removed++
		}
	}
	delete(e.aliveSeenIDs, spawnID)
	if e.deadIDs == nil {
		e.deadIDs = make(map[int]time.Time)
	}
	for id, at := range e.deadIDs {
		if now.Sub(at) > deadIDTTL {
			delete(e.deadIDs, id)
		}
	}
	e.deadIDs[spawnID] = now
	if norm != "" {
		kept := e.pipeDeaths[:0]
		for _, d := range e.pipeDeaths {
			if now.Sub(d.at) <= pipeDeathWindow {
				kept = append(kept, d)
			}
		}
		e.pipeDeaths = append(kept, pipeDeath{name: norm, at: now})
	}
	var snap TimerState
	if removed > 0 {
		snap = e.snapshot(now)
	}
	e.mu.Unlock()

	if removed > 0 {
		slog.Debug("timer-debug: removed timers on pipe death",
			"target", name, "spawn_id", spawnID, "removed", removed)
		e.hub.Broadcast(ws.Event{Type: WSEventTimers, Data: snap})
	}
}

// pipeDeathNearLocked reports whether the pipe reported a death of name
// within pipeDeathWindow of at. Caller must hold e.mu.
func (e *Engine) pipeDeathNearLocked(name string, at time.Time) bool {
	for _, d := range e.pipeDeaths {
		if d.name != name {
			continue
		}
		if diff := d.at.Sub(at); diff <= pipeDeathWindow && diff >= -pipeDeathWindow {
			return true
		}
	}
	return false
}

// normalizeNPCName returns a lowercased, trimmed form of an NPC name with any
// leading article ("a ", "an ", "the ") removed. EQ logs and the Zeal pipe
// usually agree on the surface form, but case or article quirks can sneak in
// when a name is captured from different sources (kill line vs. spell-landed
// line vs. pipe target slot). Using the normalized form for equality keeps
// removeOnKill robust to those drift cases.
func normalizeNPCName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	switch {
	case strings.HasPrefix(s, "a "):
		return s[2:]
	case strings.HasPrefix(s, "an "):
		return s[3:]
	case strings.HasPrefix(s, "the "):
		return s[4:]
	}
	return s
}

// parseCorpseTarget detects an "X's corpse" target name — the form Zeal sends
// when the player has a corpse selected — and returns the underlying NPC name
// with a flag. Both the space and underscore variants are recognised since the
// pipe may deliver either depending on the EQ build. Mirrors
// overlay.stripCorpseSuffix; kept local to avoid a cross-package dependency for
// one small string check.
func parseCorpseTarget(name string) (string, bool) {
	const spaceSuffix = "'s corpse"
	const underscoreSuffix = "'s_corpse"
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, spaceSuffix):
		return strings.TrimSpace(name[:len(name)-len(spaceSuffix)]), true
	case strings.HasSuffix(lower, underscoreSuffix):
		return strings.TrimSpace(name[:len(name)-len(underscoreSuffix)]), true
	}
	return name, false
}

// seCharm is the EQ spell effect id (SPA) for Charm in the Quarm/EQMacEmu
// spell data (spells_new.effectidN). A charm timer tracks a living pet the
// player controls, which is why it gets special handling in removeOnKill.
const seCharm = 22

// isCharmSpell reports whether a spell applies the Charm effect. Used to flag
// charm timers (Charm/Beguile/Cajoling Whispers/Allure/Dictate/Boltran's
// Agacerie) so they aren't swept up by the kill-time orphan cleanup.
func isCharmSpell(spell *db.Spell) bool {
	if spell == nil {
		return false
	}
	for _, id := range spell.EffectIDs {
		if id == seCharm {
			return true
		}
	}
	return false
}

// removeCharmTimers deletes every charm timer. Called on EventCharmBroken
// ("Your charm spell has worn off."), the generic line EQ emits for any charm
// spell breaking. Only one charm can be active per character, so clearing all
// charm-flagged timers is correct — and it's the worn-off path the charm
// triggers can't express (their per-name pattern never matches the generic
// line).
func (e *Engine) removeCharmTimers() {
	e.mu.Lock()
	removed := 0
	for k, t := range e.timers {
		if t.IsCharm {
			delete(e.timers, k)
			removed++
		}
	}
	snap := e.snapshot(time.Now())
	e.mu.Unlock()

	if removed > 0 {
		slog.Debug("timer-debug: cleared charm timers on charm break", "removed", removed)
		e.hub.Broadcast(ws.Event{Type: WSEventTimers, Data: snap})
	}
}

// ReconcileTargetEffects drops spell timers on target that an authoritative
// effect list (the player's `/pet health` reply) shows are no longer on it —
// worn off early, dispelled, or overwritten by a stronger buff, none of which
// EQ reliably logs for an NPC. keep reports whether a timer is still
// accounted for, given its name and spell id (a trigger timer's name may not
// be a spell, but its spell id still says which effect it tracks); only
// timers keep rejects are dropped.
//
// Conservative by design:
//   - only spell categories (buff/debuff/dot/mez/stun) — never charm, custom,
//     CH chain or stacked trigger rows;
//   - only timers that started before `before` (the reply's time minus a
//     margin), so a land racing the reply isn't mistaken for a missing one;
//   - targetID (the pet's spawn id, 0 when unknown) must match a timer's
//     spawn-id tag when it has one; detrimentals additionally require that
//     tag, since a same-named enemy the player is debuffing would otherwise
//     lose its timers to the pet's list. Those untagged ones are returned as
//     stale (timer ids) instead: the Pet overlay hides them from the pet
//     card, which shows them only on the strength of the name.
//
// Like a worn-off line, it honours keep-expired (the row flips to overdue
// instead of disappearing). Returns the affected spell names.
func (e *Engine) ReconcileTargetEffects(target string, targetID int, keep func(spellName string, spellID int) bool, before time.Time) (removed, stale []string) {
	norm := normalizeNPCName(target)
	if norm == "" || keep == nil {
		return nil, nil
	}
	now := time.Now()
	keepExpired := e.keepExpired()
	e.mu.Lock()
	for k, t := range e.timers {
		if t.IsCharm || t.Stacked || normalizeNPCName(t.TargetName) != norm {
			continue
		}
		detrimental := isDetrimentalCategory(t.Category)
		if !detrimental && t.Category != CategoryBuff {
			continue
		}
		if !t.StartsAt.Before(before) || keep(t.SpellName, t.SpellID) {
			continue
		}
		kid := parseKeyTargetID(k)
		switch {
		case kid != 0 && kid != targetID:
			continue // tagged to a different spawn (or the pet's id is unknown)
		case detrimental && kid == 0:
			// Untagged debuff: can't tell the pet from a same-named enemy.
			stale = append(stale, k)
			continue
		}
		if keepExpired {
			if !t.ExpiresAt.After(now) {
				continue // already flagged overdue by an earlier reply
			}
			t.ExpiresAt = now
		} else {
			delete(e.timers, k)
		}
		removed = append(removed, t.SpellName)
	}
	snap := e.snapshot(now)
	e.mu.Unlock()

	if len(removed) > 0 {
		slog.Debug("timer-debug: pet health dropped timers missing from the pet", "target", target, "spells", removed)
		e.hub.Broadcast(ws.Event{Type: WSEventTimers, Data: snap})
	}
	return removed, stale
}

// isDetrimentalCategory reports whether a timer category represents a
// hostile effect cast on an enemy. Mirrors the categories the cast index
// routes through the detrimental scope path.
// isMountName reports whether name is a player's mount ("Blesko`s Mount",
// or the underscored "Blesko`s_Mount" spawn name).
func isMountName(name string) bool {
	n := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(name), "_", " "))
	return strings.HasSuffix(n, "`s mount") || strings.HasSuffix(n, "'s mount")
}

func isDetrimentalCategory(c Category) bool {
	switch c {
	case CategoryDebuff, CategoryDot, CategoryMez, CategoryStun:
		return true
	}
	return false
}

// removeIllusionsForPlayer deletes every "Illusion: …" buff timer keyed to
// the given player. EQ's two illusion-end messages omit the race name, so
// the engine cannot pinpoint a specific timer — but only one illusion can be
// active at a time per character, so blanket-clearing them is correct.
func (e *Engine) removeIllusionsForPlayer(player string) {
	if player == "" {
		return
	}
	e.mu.Lock()
	removed := 0
	for k, t := range e.timers {
		if t.TargetName == player &&
			(t.SpellName == illusionCombinedName || strings.HasPrefix(t.SpellName, "Illusion: ")) {
			delete(e.timers, k)
			removed++
		}
	}
	snap := e.snapshot(time.Now())
	e.mu.Unlock()

	if removed > 0 {
		slog.Debug("timer-debug: removed illusion timers", "player", player, "removed", removed)
		e.hub.Broadcast(ws.Event{Type: WSEventTimers, Data: snap})
	}
}

// removeBySpellNameOrID handles a worn-off / fade signal for a spell, matching
// timers by SpellName or (when spellID > 0) SpellID, regardless of target. Used
// by StopExternal when a custom-trigger worn-off pattern fires.
//
// A "...worn off." line names no target, so it can't say WHICH instance ended.
// Policy splits by category:
//
//   - Detrimentals (mez/debuff/dot/stun) are cast on individual mobs that break
//     independently, each on its own worn-off line. So when several same-spell
//     detrimental timers are active we peel off just ONE per signal — the one
//     nearest expiry, i.e. the earliest-cast still running, which is the one
//     that would naturally drop first. Successive breaks remove the rows one at
//     a time in cast order. (Wiping all of them on the first break was the
//     reported AoE-mez bug, where every mez timer vanished at once.)
//
//   - Buffs keep wipe-all: a group buff is cast once and its members' timers
//     fade together, so the single worn-off line the caster sees clears the
//     whole set. This also preserves the SpellID-merge fade path for haste
//     buffs ("Your body slows.") that survived under the DB name.
//
//   - Stacked timers (Trigger.TimerStack) peel one, same as detrimentals: each
//     row is an independent firing (e.g. one respawn instance), so a single
//     worn-off pattern match should drop only the oldest still-running one,
//     not every stacked row for that trigger at once.
//
// A single matching timer collapses to the same result either way.
func (e *Engine) removeBySpellNameOrID(spellName string, spellID int) {
	if spellName == "" && spellID <= 0 {
		return
	}
	e.removeMatchingTimers(func(t *ActiveTimer) bool {
		return t.SpellName == spellName || (spellID > 0 && t.SpellID == spellID)
	})
}

// removeMatchingTimers ends the timers match accepts, by the rules described
// on removeBySpellNameOrID.
func (e *Engine) removeMatchingTimers(match func(*ActiveTimer) bool) {
	now := time.Now()
	keep := e.keepExpired()
	e.mu.Lock()
	var matches []string
	allDetrimental := true
	allStacked := true
	for k, t := range e.timers {
		if match(t) {
			matches = append(matches, k)
			if !isDetrimentalCategory(t.Category) {
				allDetrimental = false
			}
			if !t.Stacked {
				allStacked = false
			}
		}
	}

	// With keep-expired on, a worn-off signal flips the matched row(s) to
	// overdue (expires now) so they linger as reminders; otherwise it deletes.
	clear := func(k string) {
		if keep {
			if e.timers[k].ExpiresAt.After(now) {
				e.timers[k].ExpiresAt = now
			}
		} else {
			delete(e.timers, k)
		}
	}

	removed := 0
	if (allDetrimental || allStacked) && len(matches) > 1 {
		// Peel off only the single nearest-expiry instance.
		earliest := matches[0]
		for _, k := range matches[1:] {
			if e.timers[k].ExpiresAt.Before(e.timers[earliest].ExpiresAt) {
				earliest = k
			}
		}
		clear(earliest)
		removed = 1
	} else {
		for _, k := range matches {
			clear(k)
			removed++
		}
	}
	snap := e.snapshot(now)
	e.mu.Unlock()

	if removed > 0 {
		e.hub.Broadcast(ws.Event{Type: WSEventTimers, Data: snap})
	}
}

func (e *Engine) clearAll() {
	e.mu.Lock()
	wasEmpty := len(e.timers) == 0
	e.timers = make(map[string]*ActiveTimer)
	e.aliveSeenIDs = make(map[int]time.Time)
	e.pendingKills = nil
	e.lastAliveClearedID = 0
	snap := e.snapshot(time.Now())
	e.mu.Unlock()

	if !wasEmpty {
		e.hub.Broadcast(ws.Event{Type: WSEventTimers, Data: snap})
	}
}

// keepExpiredMaxOverdue caps how long a kept-expired timer lingers as an
// overdue reminder before the engine drops it anyway, when no
// ExpiredKeepProvider is wired. Without this backstop a row the user never
// recasts or dismisses (zoned away, logged for the night) would accumulate in
// the overlay forever. The user can tune it per overlay and per spell via
// SetExpiredKeepProvider.
const keepExpiredMaxOverdue = 60 * time.Minute

// expiryGraceWindow is how long pruneExpired holds a just-expired non-CH-chain
// timer (when keep-expired is off) before dropping it — long enough that the
// same tick's broadcast still emits the row at RemainingSeconds == 0, short
// enough that the next tick (broadcastInterval apart) removes it. This is what
// lets a fade-soon alert with a 0-second threshold fire reliably instead of
// only when scheduler jitter happens to land a broadcast on the expiry instant.
const expiryGraceWindow = broadcastInterval / 2

// isCHChainCategory reports whether c is one of the two CH-chain categories
// (main or secondary/ramp) — the only categories eligible for possible-miss
// flagging.
func isCHChainCategory(c Category) bool {
	return c == CategoryCHChain || c == CategoryCHChain2
}

// chChainMissGrace is how much longer a CH-chain timer lingers past its
// expiry, once flagged PossibleMiss, so the overlay has time to actually show
// the red state before the row disappears. Applied via missGraceUntil rather
// than by moving ExpiresAt, so the countdown itself is untouched.
const chChainMissGrace = 4 * time.Second

// chChainMissCheckDelay is how long a CH-chain callout's caster has to be
// observed starting a cast (see chchain.CastWatcher) before the timer is
// flagged PossibleMiss — independent of and much shorter than the full 10s
// CH cast window (config.CHCastSecs). A cast-begin line normally follows the
// callout within a second or two when it's going to happen at all, so
// waiting the full cast time to say "possible miss" reports it far too late
// to be actionable: by the time it would fire, the heal that needed a
// backup has already needed one for several seconds. Flagging this early is
// purely a display hint — ConfirmCast still clears it (and the row still
// runs to its normal expiry/landing) if a late confirmation arrives before
// then, e.g. a resisted-and-recast heal.
const chChainMissCheckDelay = 4 * time.Second

// pruneExpired removes timers whose expiry time has passed. With the
// keep-expired option on, a past-expiry timer is instead left in place so
// snapshot() can surface it as an overdue count-up — until it has been overdue
// longer than its linger cap (expiredKeepFor), at which point it's dropped
// regardless.
//
// CH-chain timers get extra handling, gated on chChainMissFn (nil/true means
// flagging runs — see CHChainMissProvider): an unconfirmed one (no matching
// ConfirmCast call — see chchain.CastWatcher) is flagged PossibleMiss early,
// chChainMissCheckDelay after it started, well before its full expiry. If it
// reaches its expiry still unconfirmed it lingers for chChainMissGrace via
// missGraceUntil instead of being dropped immediately, so a fizzled/
// interrupted/skipped cast stays visible on the overlay for a moment rather
// than just quietly vanishing. The grace never touches ExpiresAt, so the row's
// countdown still runs cleanly down to zero and stays there.
//
// Also resolves removeOnKill's ambiguous-kill queue every tick — see
// resolvePendingKillsLocked.
// maxRepeatCycles caps a repeating timer whose trigger sets no explicit
// TimerRepeatMax, so a stop line that never arrives can't cycle it forever.
const maxRepeatCycles = 200

// SetExternalRepeat marks the non-stacked custom timer for (name, targetName)
// as restart-on-expiry, up to maxRepeats more cycles (0 = maxRepeatCycles).
// Called by the trigger engine right after StartExternal for a trigger with
// TimerRepeat set; a refire of the same trigger restarts the timer and
// re-arms the full cycle budget.
func (e *Engine) SetExternalRepeat(name, targetName string, maxRepeats int) {
	if maxRepeats <= 0 || maxRepeats > maxRepeatCycles {
		maxRepeats = maxRepeatCycles
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, t := range e.timers {
		if t.Category == CategoryCustom && !t.Stacked && t.SpellName == name && t.TargetName == targetName {
			t.Repeat = true
			t.repeatsLeft = maxRepeats
		}
	}
}

func (e *Engine) pruneExpired() {
	now := time.Now()
	keep := e.keepExpired()
	missEnabled := e.chChainMissFn == nil || e.chChainMissFn()
	e.mu.Lock()
	e.resolvePendingKillsLocked(now)
	for name, t := range e.timers {
		if missEnabled && isCHChainCategory(t.Category) && !t.castConfirmed && !t.PossibleMiss &&
			now.Sub(t.StartsAt) >= chChainMissCheckDelay {
			t.PossibleMiss = true
		}
		if !now.After(t.ExpiresAt) {
			continue
		}
		if isCHChainCategory(t.Category) {
			// A chain callout is a one-shot event, not a buff you might want
			// an overdue reminder for, so keep-expired never applies to it —
			// stale rows would pile up in the CH Chain overlay and skew every
			// measurement the metronome derives from the feed (live cadence,
			// learned chain numbers, freshest-callout anchor). It only ever
			// lingers for the short possible-miss grace below.
			if t.PossibleMiss {
				if t.missGraceUntil.IsZero() {
					t.missGraceUntil = t.ExpiresAt.Add(chChainMissGrace)
				}
				if !now.After(t.missGraceUntil) {
					continue
				}
			}
			delete(e.timers, name)
			continue
		}
		if t.Repeat && t.repeatsLeft > 0 && t.DurationSeconds > 0 {
			// Same one-tick 0:00 grace as below, so a threshold-0 alert can
			// still observe the crossing, then restart from the old expiry —
			// not from now — so the cadence doesn't drift by a tick per cycle.
			if t.expiryGraceUntil.IsZero() {
				t.expiryGraceUntil = now.Add(expiryGraceWindow)
			}
			if !now.After(t.expiryGraceUntil) {
				continue
			}
			period := time.Duration(t.DurationSeconds * float64(time.Second))
			for !t.ExpiresAt.After(now) && t.repeatsLeft > 0 {
				t.StartsAt = t.ExpiresAt
				t.ExpiresAt = t.ExpiresAt.Add(period)
				t.repeatsLeft--
			}
			t.expiryGraceUntil = time.Time{}
			if t.ExpiresAt.After(now) {
				continue
			}
		}
		if keep && now.Sub(t.ExpiresAt) <= e.expiredKeepFor(t) {
			continue
		}
		// One-tick "just expired" grace. Hold a newly-expired timer in the
		// map for a single broadcast so snapshot() emits it once at
		// RemainingSeconds == 0 (it already clamps the negative value when
		// keep-expired is off) and the frontend can observe the downward
		// crossing that fires a fade-soon alert whose threshold is 0. The
		// prune-then-broadcast tick loop would otherwise delete the row in
		// the same tick it expires, before broadcast() runs. Mirrors the
		// respawn engine, which already keeps a row visible at 0:00 for a
		// grace window for exactly this reason. CH-chain timers (handled
		// above) keep their own missGraceUntil path; keep-expired rows never
		// reach here. expiryGraceWindow is shorter than broadcastInterval so
		// the row is gone by the next tick.
		if t.expiryGraceUntil.IsZero() {
			t.expiryGraceUntil = now.Add(expiryGraceWindow)
		}
		if !now.After(t.expiryGraceUntil) {
			continue
		}
		delete(e.timers, name)
	}
	e.mu.Unlock()
}

// ConfirmCast marks the CH-chain timer identified by (name, targetName) as
// confirmed cast, so pruneExpired won't flag it a possible miss. Called via
// chchain.Matcher.NoteCastBegin when the caster of that timer's chain callout
// is observed starting a cast around the same moment.
//
// The name is the matcher's full callout label ("#2  Larzek  ← Eruna"), which
// embeds the chain position AND the caster; together with the target it names
// exactly one callout. Addressing the timer this way rather than by target is
// the whole point: every cleric in a CH chain heals the SAME tank, so a
// target-keyed lookup cannot tell whose cast just started. The previous
// per-target FIFO therefore attributed each cast-begin to whichever callout on
// that tank happened to be oldest — usually a different cleric's, three slots
// back — which flagged healers who cast perfectly and then un-flagged them a
// few seconds later when a later cast drifted onto their row.
//
// Also clears PossibleMiss if it was already set, so a genuinely late
// confirmation (a resisted-and-recast heal) turns a red bar back to normal.
func (e *Engine) ConfirmCast(name, targetName string) {
	if name == "" {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, t := range e.timers {
		if !isCHChainCategory(t.Category) || t.SpellName != name || t.TargetName != targetName {
			continue
		}
		t.castConfirmed = true
		t.PossibleMiss = false
		return
	}
}

// UnconfirmCast reverses ConfirmCast for the CH-chain timer whose caster is
// caster, if one is currently confirmed and its cast window (StartsAt to
// ExpiresAt) still covers ts. Called via chchain.Matcher.NoteCastInterrupted
// when that caster's cast is observed being interrupted after having already
// begun — without this, a confirmed timer whose cast is subsequently broken
// quietly runs out and disappears looking identical to a landed heal, since
// ConfirmCast only ever checked that a cast STARTED. Sets PossibleMiss
// immediately rather than waiting for pruneExpired's chChainMissCheckDelay:
// an interrupt is positive evidence of failure, not just an absence of
// confirmation.
//
// There's no separate per-cast identity to key off — chain timers are
// addressed by (label, target) throughout — so this matches the same
// caster suffix the label was built with at creation time ("#2  Larzek  ←
// Eruna"; see Matcher.matchAndStart) rather than an exact (name, target)
// pair like ConfirmCast, since the caller here only knows the caster.
func (e *Engine) UnconfirmCast(caster string, ts time.Time) {
	if caster == "" {
		return
	}
	suffix := "← " + caster
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, t := range e.timers {
		if !isCHChainCategory(t.Category) || !t.castConfirmed {
			continue
		}
		if ts.Before(t.StartsAt) || ts.After(t.ExpiresAt) {
			continue
		}
		if !strings.HasSuffix(t.SpellName, suffix) {
			continue
		}
		t.castConfirmed = false
		t.PossibleMiss = true
		return
	}
}

// SetCasterMana updates the CH-chain timer keyed by (name, targetName) with
// the caster's self-reported remaining mana percentage, parsed by
// chchain.Matcher from the callout's trailing free-text note (e.g. "94%
// remaining"). A side-channel update rather than a StartExternal parameter:
// name doubles as the timer's map key, and mana changes on every callout, so
// baking it in would mint a new key each cast instead of restarting the same
// position's existing bar.
func (e *Engine) SetCasterMana(name, targetName string, pct int) {
	if name == "" {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, t := range e.timers {
		if !isCHChainCategory(t.Category) || t.SpellName != name || t.TargetName != targetName {
			continue
		}
		t.CasterManaPct = &pct
		return
	}
}

func (e *Engine) broadcast() {
	e.mu.Lock()
	snap := e.snapshot(time.Now())
	e.mu.Unlock()
	e.hub.Broadcast(ws.Event{Type: WSEventTimers, Data: snap})
}

// snapshot builds an immutable TimerState. Must be called with e.mu held.
func (e *Engine) snapshot(now time.Time) TimerState {
	timers := make([]ActiveTimer, 0, len(e.timers))
	keep := e.keepExpired()
	for key, t := range e.timers {
		remaining := t.ExpiresAt.Sub(now).Seconds()
		entry := *t
		entry.TargetID = parseKeyTargetID(key)
		if remaining < 0 {
			if keep {
				// Overdue: report the (negative) seconds-since-expiry so the
				// overlay can render a count-up "needs refresh" row, and flag
				// it so the frontend can style it distinctly. These sort to the
				// top (most negative first) — most urgent.
				entry.Expired = true
			} else {
				remaining = 0
			}
		}
		entry.RemainingSeconds = remaining
		timers = append(timers, entry)
	}
	// Pinned timers float to the top as a group — set via Trigger.Pinned, this
	// keeps raid/boss timers visible without them shifting down the list as
	// unrelated timers count lower. Within each group (pinned, then unpinned),
	// MaybeDead rows sink below live ones so a raid's worth of possibly-dead
	// debuffs can't push the live timers off the overlay, then sort ascending
	// by remaining time so the most urgent timer leads.
	less := func(a, b ActiveTimer) bool {
		if a.Pinned != b.Pinned {
			return a.Pinned
		}
		if a.MaybeDead != b.MaybeDead {
			return b.MaybeDead
		}
		return a.RemainingSeconds < b.RemainingSeconds
	}
	for i := 1; i < len(timers); i++ {
		for j := i; j > 0 && less(timers[j], timers[j-1]); j-- {
			timers[j], timers[j-1] = timers[j-1], timers[j]
		}
	}
	// A window kept from before a disconnect belongs to that character only;
	// after a switch to another character it no longer applies.
	var ids []int
	if e.pipeSelfBuffChar == "" || strings.EqualFold(e.pipeSelfBuffChar, e.activePlayerName()) {
		ids = append([]int(nil), e.pipeSelfBuffIDs...)
	}
	return TimerState{
		Timers:           timers,
		LastUpdated:      now,
		SelfBuffSpellIDs: ids,
		SelfBuffsStale:   len(ids) > 0 && e.pipeSelfBuffStale,
	}
}

// rescaleFormulaDuration re-runs spell's duration formula at the caster's
// actual level when a trigger's typed duration is just that formula evaluated
// at some level — which is how every built-in pack value is derived. Pack
// values were seeded at the old level-60 cap, so without this a level-65
// caster's tash/slow/charm timers run short. A duration that matches no level
// is a deliberate user override and passes through unchanged.
func (e *Engine) rescaleFormulaDuration(spell *db.Spell, durationSecs float64, target string, at time.Time) float64 {
	if !isFormulaDuration(spell, durationSecs) {
		return durationSecs
	}
	castByMe := e.activeCanCast(spell) ||
		e.recentSelfCastMatches(spell.Name, target, isSingleTargetSpellType(spell.TargetType))
	if ticks := SpellDurationTicks(spell, e.casterLevelFor(spell, castByMe, target, at)); ticks > 0 {
		return float64(ticks) * eqTickSeconds
	}
	return durationSecs
}

// isFormulaDuration reports whether durationSecs equals spell's formula
// duration at any level up to the cap. For a spell that fades one tick late,
// the value without that tick also counts: pack timers saved before the
// extra tick existed then pick it up.
func isFormulaDuration(spell *db.Spell, durationSecs float64) bool {
	late := fadesOneTickLate(spell)
	for lvl := 1; lvl <= defaultCasterLevel; lvl++ {
		ticks := SpellDurationTicks(spell, lvl)
		if float64(ticks)*eqTickSeconds == durationSecs ||
			(late && ticks > 1 && float64(ticks-1)*eqTickSeconds == durationSecs) {
			return true
		}
	}
	return false
}

// applyDurationModifiers extends baseDurationSec by any matching item/AA
// duration focuses for the active character. Returns baseDurationSec unchanged
// when no character context is configured, no modifiers apply, or any lookup
// fails (errors are logged at info level — a missing Quarmy file just means
// "no extensions yet" and shouldn't break timers).
func (e *Engine) applyDurationModifiers(spell *db.Spell, baseDurationSec float64) float64 {
	if e.charCtx == nil {
		return baseDurationSec
	}
	eqPath, charName, casterClass := e.charCtx()
	if eqPath == "" || charName == "" {
		return baseDurationSec
	}

	contribs, permIllusion, ok := e.contributorsFor(eqPath, charName)
	if !ok {
		return baseDurationSec
	}

	// Permanent Illusion AA: EQMacEmu overrides the duration of any self-cast
	// illusion (SPA 58) to a flat 10000 ticks (~16h40m) — the formula duration
	// and AA/item focus percentages never enter into it.
	if permIllusion && buffmod.HasIllusionEffect(spell.EffectIDs[:]) {
		slog.Debug("timer-debug: permanent illusion override",
			"name", spell.Name,
			"base_sec", int(baseDurationSec),
			"override_sec", buffmod.PermanentIllusionDurationSec,
		)
		return float64(buffmod.PermanentIllusionDurationSec)
	}

	spellType := buffmod.SpellTypeBeneficial
	if spell.GoodEffect != 1 {
		spellType = buffmod.SpellTypeDetrimental
	}
	res := buffmod.Resolve(
		spell.ID, spell.Name,
		buffmod.SpellLevelForClass(spell.ClassLevels, casterClass),
		e.activeLevel(),
		int(baseDurationSec),
		spell.CastTime, // SPA 143 (min cast time) filter
		spellType,
		spell.EffectIDs[:],
		contribs,
		casterClass,
		spell.ClassLevels,
	)
	if res.ExtendedDurationSec <= 0 || res.ExtendedDurationSec == int(baseDurationSec) {
		return baseDurationSec
	}
	slog.Debug("timer-debug: applied duration modifiers",
		"name", spell.Name,
		"base_sec", int(baseDurationSec),
		"extended_sec", res.ExtendedDurationSec,
		"aa_pct", res.DurationAAPercent,
		"item_pct", res.DurationItemPercent,
	)
	return float64(res.ExtendedDurationSec)
}

// contributorsFor returns the cached buffmod contributors for charName plus
// whether the character has the Permanent Illusion AA, recomputing from the
// Quarmy export if the cache is empty or stale. The final bool is false when
// computation failed (e.g. no export yet) — callers should fall back to the
// unextended duration.
func (e *Engine) contributorsFor(eqPath, charName string) ([]buffmod.Modifier, bool, bool) {
	e.modMu.Lock()
	if e.modCharName == charName && e.modContribs != nil {
		c, p := e.modContribs, e.modPermIllusion
		e.modMu.Unlock()
		return c, p, true
	}
	e.modMu.Unlock()

	res, err := buffmod.Compute(eqPath, charName, e.db)
	if err != nil {
		slog.Debug("timer-debug: buffmod.Compute failed (using base duration)",
			"character", charName, "err", err)
		return nil, false, false
	}

	e.modMu.Lock()
	e.modCharName = charName
	e.modContribs = res.Contributors
	e.modPermIllusion = res.PermanentIllusion
	c, p := e.modContribs, e.modPermIllusion
	e.modMu.Unlock()
	return c, p, true
}

// categorize determines the timer category from a spell's effect IDs and the
// goodEffect flag. Checked in priority order: mez > stun > DoT > buff/debuff.
//
// The mez/stun/DoT precedence intentionally runs first so a damage-over-time
// spell with goodEffect=1 (rare but it happens for certain proc effects)
// still surfaces as a DoT.
func categorize(spell *db.Spell) Category {
	// A self-targeted beneficial spell is always a buff, even when one of its
	// effect slots carries a negative HP value. That slot is an HP cost/drain
	// component (e.g. Ancient: Master of Death's -63 HP), not a damage-over-time
	// — you can't DoT or debuff yourself — so it must not trip the DoT detection
	// below. Enemy-targeted goodEffect=1 DoT procs (target type != self) are
	// unaffected and still surface as DoTs.
	selfBuff := spell.GoodEffect == 1 && spell.TargetType == targetTypeSelf
	for i, effID := range spell.EffectIDs {
		switch effID {
		case 18: // Mesmerize
			return CategoryMez
		case 23: // Stun
			return CategoryStun
		case 0:
			// Effect 0 is HP: positive base = heal/regen, negative = damage over time.
			if spell.EffectBaseValues[i] < 0 && !selfBuff {
				return CategoryDot
			}
		}
	}
	// spells_new.goodEffect is authoritative for buff vs debuff classification:
	// EQ devs hand-flag every beneficial spell. Target type alone misses
	// single-target friendly buffs (target type 5 with goodEffect=1).
	if spell.GoodEffect == 1 {
		return CategoryBuff
	}
	// Override for self-target item clickies that the source data
	// mis-flags as detrimental. Maelin's Magical Concoction (the Velious
	// Enchanter clicky mana buff) ships as goodEffect=0 in the PEQ data
	// even though it's a beneficial self-only buff — without this it ends
	// up in the detrimental overlay. The combined "self target + no class
	// can cast it" check keeps the override narrow enough that legitimate
	// player-cast debuffs aren't reclassified.
	if spell.TargetType == targetTypeSelf && isItemClicky(spell) {
		return CategoryBuff
	}
	return CategoryDebuff
}
