// Package spelltimer tracks active EverQuest spell timers (buffs, debuffs, DoTs,
// mez, stuns) by watching parsed log events. Durations are calculated using
// EQ's server-tick formula (1 tick = 6 seconds). Timer state is broadcast
// over WebSocket and exposed via REST.
package spelltimer

import (
	"encoding/json"
	"time"
)

// WSEventTimers is the WebSocket event type emitted when timer state changes.
const WSEventTimers = "overlay:timers"

// eqTickSeconds is the duration of one EverQuest server tick in seconds.
const eqTickSeconds = 6.0

// defaultCasterLevel is used for duration calculations when the caster's level
// isn't known (another player's cast, or no character data yet). Project
// Quarm's level cap is 65 since PoP; many formulas (charm, tash, slow, malo…)
// still scale between 60 and 65, so assume a max-level caster.
const defaultCasterLevel = 65

// Category classifies an active spell timer by its game mechanic role.
type Category string

const (
	CategoryBuff   Category = "buff"
	CategoryDebuff Category = "debuff"
	CategoryMez    Category = "mez"
	CategoryDot    Category = "dot"
	CategoryStun   Category = "stun"
	// CategoryCHChain is for Complete-Heal-chain countdown bars driven by the
	// CH-chain matcher off raid chat, shown in the dedicated CH Chain overlay.
	CategoryCHChain Category = "ch_chain"
	// CategoryCHChain2 is the secondary (ramp/split) heal chain — calls
	// matching the user's secondary pattern, viewable in the CH Chain
	// overlay's second tab and watchable by the metronome.
	CategoryCHChain2 Category = "ch_chain_2"
	// CategoryCustom is for generic user timers that aren't buffs or
	// detrimental spells — manual countdowns started from the Custom Timers
	// panel and trigger-driven timers with timer_type "custom". Shown in
	// the dedicated Custom Timers overlay.
	CategoryCustom Category = "custom"
)

// ActiveTimer represents one spell that is currently ticking down.
type ActiveTimer struct {
	// ID is the unique key in the engine's timer map. For spell-derived
	// timers it's "<spell name>@<target name>"; for trigger-driven timers
	// (no associated target) it's "<trigger name>@". A Stacked timer appends
	// "#<n>" (a per-name counter) so repeat firings never collide; SpellName
	// itself is left unchanged so the visible label doesn't show the suffix.
	ID        string `json:"id"`
	SpellName string `json:"spell_name"`
	SpellID   int    `json:"spell_id"`
	// Icon is spells_new.new_icon for the source spell, used by the UI to
	// render a gembook-style icon next to each timer bar. 0 for
	// trigger-driven timers that don't have a resolved spell.
	Icon int `json:"icon,omitempty"`

	// TargetName is the recipient of the spell. For self-cast / buffs on
	// the active player it's the player's character name (the engine
	// resolves "you" / cast_on_you events to the active character so the
	// key is consistent regardless of which character's log we read).
	// Empty for trigger-driven timers that don't carry a target.
	TargetName string `json:"target_name"`
	// TargetID is the spawn id this timer is pinned to, 0 when it isn't
	// (see keyTargetTokenLocked). Derived from the key on each snapshot. A
	// non-zero id is proven: the timer belongs to that exact spawn.
	TargetID int `json:"target_id,omitempty"`

	Category Category `json:"category"`

	// CasterCharacter is the active character (per CharacterContext) at the
	// moment this timer was created — i.e. whichever character's log was
	// being tailed when the spell landed or the trigger fired. Empty when no
	// character context was available (tests, early startup). Purely a
	// display hint: the engine never re-evaluates or prunes existing timers
	// when the active character changes, so alt-swapping and crash recovery
	// keep working exactly as before. The frontend's "hide other
	// characters' timers" setting uses this to filter the view without
	// touching the underlying timer, so switching back to the casting
	// character brings the row right back.
	CasterCharacter string `json:"caster_character,omitempty"`

	// CastAt is the log timestamp when the spell took effect (post PR1-3 this
	// is the same as StartsAt; pre-PR1-3 it was the begin-cast timestamp).
	CastAt time.Time `json:"cast_at"`
	// StartsAt is when the spell lands and the timer begins counting down.
	StartsAt time.Time `json:"starts_at"`
	// ExpiresAt is when the buff is expected to fade.
	ExpiresAt time.Time `json:"expires_at"`

	DurationSeconds  float64 `json:"duration_seconds"`
	RemainingSeconds float64 `json:"remaining_seconds"`

	// Expired is set on the broadcast copy of a timer that has passed its
	// expiry while the user's "keep expired timers" option is on: the row
	// lingers as an overdue reminder and RemainingSeconds goes negative (the
	// seconds it has been overdue). Always false in the default
	// drop-on-expiry mode. Computed per-broadcast in snapshot(); never stored.
	Expired bool `json:"expired,omitempty"`

	// DisplayThresholdSecs is a per-timer override for the user-configured
	// global display threshold. > 0 means "only show me when remaining
	// time falls at or below this value"; 0 means "let the frontend resolve
	// against the global default for my category". Set on a per-trigger
	// basis (Trigger.DisplayThresholdSecs); spell-landed-driven timers
	// always emit 0 here so a config change updates them retroactively.
	DisplayThresholdSecs float64 `json:"display_threshold_secs"`

	// TimerAlerts is opaque per-trigger fading-soon configuration carried
	// through to the frontend as JSON. Spelltimer never introspects it; it
	// just stores and emits whatever the trigger engine handed in. Empty
	// (nil) for spell-cast-driven timers.
	TimerAlerts json.RawMessage `json:"timer_alerts,omitempty"`

	// BarColor is an optional per-trigger CSS color for this timer's overlay
	// bar (e.g. "#22c55e"). Empty means the overlay uses its automatic
	// category/remaining-based color. Set only on trigger-driven timers that
	// carry a Trigger.BarColor; spell-landed-driven timers leave it empty.
	BarColor string `json:"bar_color,omitempty"`

	// Pinned keeps this timer floating at the top of its overlay, ahead of
	// the normal ascending-remaining-time sort — set from Trigger.Pinned so
	// raid leaders can keep signature-spell/boss timers visible without them
	// shifting down the list as unrelated timers count lower. Always false
	// for spell-landed-driven timers unless merged with trigger metadata
	// that carries it (see StartExternal's same-spell-name merge).
	Pinned bool `json:"pinned,omitempty"`

	// CustomGroup selects which Custom Timers window this timer renders in
	// (a TimerGroup.ID from the trigger package, kept as a plain string here
	// the same way Category avoids importing the trigger package). Only
	// meaningful when Category is CategoryCustom; empty means the original/
	// default Custom Timers window.
	CustomGroup string `json:"custom_group,omitempty"`

	// Stacked marks a timer created by a trigger with "stack timers" enabled
	// (Trigger.TimerStack): instead of one row per trigger that restarts on
	// every firing, each firing gets its own independent row sharing the same
	// SpellName. StartExternal appends a counter to the map key so these rows
	// never collide, and this flag lets removeOnKill / worn-off handling treat
	// them differently from an ordinary single-instance custom timer. Always
	// false outside CategoryCustom. Internal-only; the frontend doesn't need it.
	Stacked bool `json:"-"`
	// Instances counts the same-named mobs one detrimental row stands for
	// when a single cast landed on several of them (an AE mez on a pack of
	// identical adds, with no spawn ids to tell them apart). Each "Your X
	// spell has worn off." takes one away; the row goes when the last does.
	// 0 or 1 means a single mob.
	Instances int `json:"instances,omitempty"`
	// landedAt is when the row's spell last landed, to tell another
	// recipient of the same cast (seconds apart) from a later refresh.
	landedAt time.Time
	// clearOnContext is set by StartExternalWithPolicy: the timer is
	// removed by ClearContextTimers on a zone/character/replay change.
	clearOnContext bool

	// Repeat restarts the timer on expiry (Trigger.TimerRepeat) instead of
	// dropping it; repeatsLeft counts down the remaining cycles.
	Repeat      bool `json:"repeat,omitempty"`
	repeatsLeft int

	// IsCharm marks a timer whose source spell is a Charm effect (SPA 22).
	// Charm represents an ongoing pet the player controls, so — unlike a
	// debuff or mez — its timer must survive the death of *other* mobs,
	// including a different mob that shares the pet's name (EQ logs carry no
	// spawn id to tell them apart). removeOnKill skips charm timers on both
	// the orphan sweep and a log-driven name match; they clear only via
	// EventCharmBroken (charm expiry / resist break / manual /pet), their own
	// duration expiry, or the Zeal corpse-target signal (player killed their
	// own targeted pet). Exposed so the Pet overlay can pin the charm bar.
	IsCharm bool `json:"is_charm,omitempty"`

	// CasterManaPct is the caster's self-reported remaining mana percentage,
	// parsed from a CategoryCHChain / CategoryCHChain2 callout's trailing
	// free-text note (see chchain.Matcher and Engine.SetCasterMana). nil when
	// the callout didn't include one; a pointer (rather than an int with
	// omitempty) so a genuine 0% doesn't get hidden as "no data".
	CasterManaPct *int `json:"caster_mana_pct,omitempty"`

	// TargetIsCaster flags a timer whose TargetName is the NPC that CAST the
	// effect, not the one it landed on — e.g. a raid boss's own signature-spell
	// recast timer (Fling, Caustic Mist), bound to the boss via bosscast.go's
	// cast-start correlation rather than to whichever raid member the spell
	// actually hit. Every other timer's TargetName is the recipient (the mob
	// with a debuff on it, the player with a buff), so the NPC Timers tab uses
	// this to badge "this NPC's own cooldown" rows apart from "affecting this
	// NPC" rows even though both key off the same TargetName. Always false
	// outside trigger-driven detrimental timers.
	TargetIsCaster bool `json:"target_is_caster,omitempty"`

	// PossibleMiss flags a CategoryCHChain / CategoryCHChain2 timer whose
	// caster was never observed starting a cast (see Engine.ConfirmCast)
	// within chChainMissCheckDelay of the callout — a likely fizzle,
	// interrupt, or skipped cast. Purely a display hint: it never changes the
	// timer's countdown, only how the CH Chain overlay colors the row. Always
	// false for every other category.
	PossibleMiss bool `json:"possible_miss,omitempty"`

	// MaybeDead flags a spawn-id-tagged detrimental timer (see
	// engine.go's keyTargetTokenLocked) whose specific instance could NOT be
	// confirmed dead or alive after a same-named mob died elsewhere — a kill
	// credited to someone other than the active character, with no
	// corroborating corpse-target signal (see removeOnKill and
	// resolvePendingKillsLocked). The engine deliberately never guesses and
	// deletes a timer on ambiguous evidence like this; instead it leaves the
	// row up and flags it so the overlay can dim it and mark it "?" — "a
	// mob with this name just died; this MIGHT be it." Clears the moment the
	// player retargets that exact instance and the pipe confirms it's still
	// alive, or the timer is removed outright once exact spawn-id evidence
	// (a corpse-target signal) identifies it as the one that died. Always
	// false for an untagged timer, which has no way to be identified this
	// precisely in the first place.
	MaybeDead bool `json:"maybe_dead,omitempty"`

	// castConfirmed marks a CH-chain timer whose caster was observed
	// starting a cast around the chain callout (Engine.ConfirmCast, driven by
	// chchain.CastWatcher via Matcher.NoteCastBegin), so pruneExpired won't
	// flag it PossibleMiss. Internal-only.
	castConfirmed bool `json:"-"`

	// missGraceUntil holds a CH-chain timer in the feed a few seconds past
	// its expiry so the overlay can finish showing a possible-miss row rather
	// than having it vanish mid-flag. Deliberately separate from ExpiresAt:
	// extending ExpiresAt itself would push RemainingSeconds back up, which
	// made the overlay bar visibly re-inflate and — because the metronome
	// derives its anchor from RemainingSeconds — desynced the metronome by
	// the grace amount. Zero when no grace is pending. Internal-only.
	missGraceUntil time.Time `json:"-"`

	// expiryGraceUntil holds a just-expired non-CH-chain timer in the map for
	// one extra broadcast (see expiryGraceWindow) so snapshot() emits it once
	// at RemainingSeconds == 0 before pruneExpired drops it. Without this the
	// prune-then-broadcast tick loop deletes the row in the same tick it
	// expires, so the frontend never observes the downward crossing to 0 and
	// a fade-soon alert whose threshold is 0 fires only on scheduler jitter.
	// Only set when "keep expired timers" is off (that mode already lingers
	// the row with a negative RemainingSeconds). Zero when no grace is
	// pending. Internal-only.
	expiryGraceUntil time.Time `json:"-"`
}

// TimerState is the full payload broadcast via WebSocket and returned by the
// REST API. Timers are sorted by remaining time ascending (most urgent first).
type TimerState struct {
	Timers      []ActiveTimer `json:"timers"`
	LastUpdated time.Time     `json:"last_updated"`
	// SelfBuffSpellIDs is the active character's buff window as reported by
	// the Zeal pipe, as spell ids in slot order. Absent without a pipe
	// snapshot for the active character; consumers fall back to Timers.
	SelfBuffSpellIDs []int `json:"self_buff_spell_ids,omitempty"`
	// SelfBuffsStale is true when SelfBuffSpellIDs is the last window seen
	// before the pipe disconnected (camped / logged out), kept until the
	// next pipe update rather than dropped.
	SelfBuffsStale bool `json:"self_buffs_stale,omitempty"`
}
