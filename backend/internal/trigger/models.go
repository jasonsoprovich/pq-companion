// Package trigger implements a regex-based trigger engine that matches
// EverQuest log lines and fires configured actions (overlay text, history log).
package trigger

import (
	"errors"
	"time"
)

// WSEventTriggerFired is the WebSocket event type emitted when a trigger fires.
const WSEventTriggerFired = "trigger:fired"

// WSEventTriggerTestLine and WSEventTriggerTestStatus are emitted by a
// real-time Trigger Tester session (see tester.go): one TestLineResult per
// pasted line as it's processed, and a {state, errors?} status snapshot when
// playback starts and ends.
const (
	WSEventTriggerTestLine   = "trigger:test:line"
	WSEventTriggerTestStatus = "trigger:test:status"
)

// ActionType identifies the kind of action a trigger fires.
type ActionType string

const (
	// ActionOverlayText displays text in the trigger overlay window.
	ActionOverlayText ActionType = "overlay_text"
	// ActionPlaySound plays a local audio file.
	ActionPlaySound ActionType = "play_sound"
	// ActionTextToSpeech speaks text aloud using the system TTS engine.
	ActionTextToSpeech ActionType = "text_to_speech"
	// ActionClipboard writes text to the system clipboard. The content lives
	// in Action.Text and so receives the same {1}/$1 capture substitution as
	// overlay/TTS text — e.g. "/tar {1}" becomes "/tar Soandso" so the user
	// can paste a ready-made command into EverQuest.
	ActionClipboard ActionType = "clipboard"
	// ActionDiscordWebhook posts Action.Text (after the usual {1}/$1
	// substitution) to a Discord incoming webhook, identified by
	// Action.WebhookID — see that field's doc comment for why the URL itself
	// never lives on the action.
	ActionDiscordWebhook ActionType = "discord_webhook"
)

// TimerType identifies the overlay a trigger-driven timer should appear on.
type TimerType string

const (
	// TimerTypeNone means the trigger does not start a spell timer on match.
	TimerTypeNone TimerType = "none"
	// TimerTypeBuff starts a timer on the Buff overlay when the trigger fires.
	TimerTypeBuff TimerType = "buff"
	// TimerTypeDetrimental starts a timer on the Detrimental overlay.
	TimerTypeDetrimental TimerType = "detrimental"
	// TimerTypeCustom starts a timer on the Custom Timers overlay — generic
	// countdowns that aren't buffs or detrimental spells.
	TimerTypeCustom TimerType = "custom"
)

// ActionPosition is the on-screen placement of an overlay_text alert.
// Coordinates are in the trigger overlay window's local space (top-left
// origin), in CSS pixels. Nil means the renderer should use the default
// stacking layout.
type ActionPosition struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// Action describes a single effect fired when a trigger matches a log line.
type Action struct {
	Type         ActionType `json:"type"`
	Text         string     `json:"text"`          // overlay text or TTS speech text
	DurationSecs float64    `json:"duration_secs"` // seconds to show overlay text (0 = default 5s)
	Color        string     `json:"color"`         // optional hex color for overlay text
	SoundPath    string     `json:"sound_path"`    // local file path for play_sound action
	Volume       float64    `json:"volume"`        // playback volume 0.0–1.0 (0 = default 1.0)
	Voice        string     `json:"voice"`         // TTS voice name (empty = system default)

	// Position pins this overlay_text action to a fixed location instead of
	// the default stacking layout. Nil = stack with other alerts.
	Position *ActionPosition `json:"position,omitempty"`
	// FontSize overrides the default overlay font size in CSS pixels.
	// 0 = use the renderer default.
	FontSize int `json:"font_size,omitempty"`
	// GlowColor overrides the text-glow (outer text-shadow) hex color for
	// this overlay_text action. Empty = the global default glow color, or —
	// when that is also unset — a glow derived from the text color (the
	// pre-existing behaviour).
	GlowColor string `json:"glow_color,omitempty"`
	// FontFamily overrides the overlay font for this action. It names a font
	// installed on the user's machine (the editor offers a curated list of
	// fonts that ship with Windows, so a pack import can't reference a font
	// the user doesn't have without it falling back gracefully). Empty = the
	// global default font, or the renderer's system-ui stack when that is
	// unset too.
	FontFamily string `json:"font_family,omitempty"`
	// Align controls how a pinned Position anchors relative to the text:
	// "left" keeps the saved point as the text's left edge (so the text
	// grows rightward as its length changes), "center" keeps the point at
	// the text's horizontal center (grows evenly both ways), "right" keeps
	// it as the right edge (grows leftward). Also used as the CSS text-align
	// of the rendered text, and — via alignSelf on the alert's stack entry —
	// how it sits within an unpinned (stacking) alert column too. Empty =
	// inherit the global Preferences.DefaultOverlayTextAlign default, itself
	// falling back to "left" so upgrading users see no change.
	Align string `json:"align,omitempty"`

	// WebhookID references a Preferences.DiscordWebhooks entry by ID for a
	// discord_webhook action — the URL itself is deliberately never stored
	// here. A webhook URL is a bearer credential (anyone who has it can post
	// into that channel), and Action values round-trip through trigger
	// category/pack export (internal/trigger/packs.go), which has no field
	// stripping. Keeping only an opaque ID on the action means exporting a
	// pack can never leak a URL; importing shows "no webhook selected" the
	// same way a missing StreamKit link does, and the user picks/creates one
	// locally.
	WebhookID string `json:"webhook_id,omitempty"`
}

// TimerAlertType identifies the kind of alert fired when a timer-bound
// trigger crosses one of its configured "fading soon" thresholds.
type TimerAlertType string

const (
	TimerAlertTypePlaySound    TimerAlertType = "play_sound"
	TimerAlertTypeTextToSpeech TimerAlertType = "text_to_speech"
	// TimerAlertTypeOverlayText pops the same on-screen text alert a regular
	// overlay_text Action would, in the trigger overlay window — see the
	// overlay-text field block below.
	TimerAlertTypeOverlayText TimerAlertType = "overlay_text"
)

// TimerAlert is a per-trigger "fading soon" notification that fires when the
// trigger's spell timer crosses a remaining-seconds threshold. Each trigger
// can carry an arbitrary list (e.g. 300s + 60s for a long buff, 10s for a
// mez). Empty list = no fading alert.
type TimerAlert struct {
	ID          string         `json:"id"`
	Seconds     float64        `json:"seconds"`
	Type        TimerAlertType `json:"type"`
	SoundPath   string         `json:"sound_path"`
	Volume      int            `json:"volume"` // 0–100
	TTSTemplate string         `json:"tts_template"`
	Voice       string         `json:"voice"`
	TTSVolume   int            `json:"tts_volume"` // 0–100

	// Overlay-text fields, used only when Type == TimerAlertTypeOverlayText.
	// Mirror Action's overlay_text fields exactly (same shared editor renders
	// both) so a fading-soon overlay alert looks and behaves identically to a
	// regular trigger overlay_text action. Text supports the same {1}/$1/
	// {target} capture substitution as TTSTemplate (resolved in
	// marshalTimerAlerts) plus a {spell} token filled in client-side once the
	// timer's resolved spell name is known — same convention as TTSTemplate.
	Text         string          `json:"text,omitempty"`
	DurationSecs float64         `json:"duration_secs,omitempty"`
	Color        string          `json:"color,omitempty"`
	Position     *ActionPosition `json:"position,omitempty"`
	FontSize     int             `json:"font_size,omitempty"`
	GlowColor    string          `json:"glow_color,omitempty"`
	FontFamily   string          `json:"font_family,omitempty"`
	Align        string          `json:"align,omitempty"`
}

// ExtraPattern is one additional match pattern on a log-source trigger,
// individually toggleable without being deleted. The trigger fires when the
// primary Pattern OR any enabled extra pattern matches ("any" semantics) —
// the matching pattern's capture groups feed the action text, so several
// related captures (e.g. a tracking trigger's "X is ahead / behind / left")
// can share one trigger's actions and category.
type ExtraPattern struct {
	Pattern string `json:"pattern"`
	Enabled bool   `json:"enabled"`

	// Per-pattern timer overrides for merged spell-line triggers (one "Mez"
	// trigger covering several spells with different durations). When this
	// pattern is the one that matched, a non-zero TimerDurationSecs replaces
	// the trigger's duration and a non-zero SpellID replaces the trigger's
	// spell link (for icon + item/AA duration-focus resolution). Zero values
	// inherit from the trigger. Meaningless on alert-only triggers.
	TimerDurationSecs float64 `json:"timer_duration_secs,omitempty"`
	SpellID           int     `json:"spell_id,omitempty"`
}

// BossCaster is one raid NPC that casts a trigger's spell. DurationSecs, when
// non-zero, overrides the trigger's timer duration for this caster — used
// when two bosses' spells share one land line but recast at different rates
// (Caustic Mist 24s vs Putrefy Flesh 30s).
type BossCaster struct {
	Name         string  `json:"name"`
	DurationSecs float64 `json:"duration_secs,omitempty"`
}

// bindsBossCaster reports whether t fires through the boss-cast tracker: a
// detrimental timer with known casters and no capture group of its own
// naming the target, or a timerless alert with known casters (a raid cure
// alert whose land line is also a player buff's fade, see raidFadeLines),
// which then fires only when one of its casters was just seen casting or
// is the live target.
func (t *Trigger) bindsBossCaster() bool {
	if len(t.BossCasters) == 0 || t.TimerTargetCapture != "" {
		return false
	}
	switch t.TimerType {
	case TimerTypeDetrimental, TimerTypeNone, "":
		return true
	}
	return false
}

// SourceLog and SourcePipe are the legal values for Trigger.Source.
const (
	SourceLog  = "log"
	SourcePipe = "pipe"
)

// PipeConditionKind identifies which kind of ZealPipe event a pipe-source
// trigger matches.
type PipeConditionKind string

const (
	// PipeKindTargetHPBelow fires when the target's HP percentage transitions
	// from above HPThreshold to at-or-below. Refires only after HP rises back
	// above threshold and drops again — no spam at every pipe tick. Optional
	// filters: TargetName (case-insensitive) and SpecialAbility (the target's
	// NPC row must have that special ability code, e.g. 2 = Enrage).
	PipeKindTargetHPBelow PipeConditionKind = "target_hp_below"
	// PipeKindTargetName fires when the player's target name becomes the
	// configured TargetName (case-sensitive). Dedupes on consecutive identical
	// matches.
	PipeKindTargetName PipeConditionKind = "target_name"
	// PipeKindBuffLanded fires when SpellName appears in the player's buff
	// slots (transition from absent to present).
	PipeKindBuffLanded PipeConditionKind = "buff_landed"
	// PipeKindBuffFaded fires when SpellName disappears from the player's
	// buff slots (transition from present to absent).
	PipeKindBuffFaded PipeConditionKind = "buff_faded"
	// PipeKindPipeCommand fires when the player types `/pipe <Text>` in-game
	// and the text matches (case-sensitive, exact). One-shot per /pipe entry.
	PipeKindPipeCommand PipeConditionKind = "pipe_command"
	// PipeKindBuffStripped fires when one of the player's own buffs leaves
	// the buff window with more than two ticks left and nothing replaced it
	// (dispelled, or clicked off). SpellName is optional; empty matches any
	// buff. Needs Zeal.
	PipeKindBuffStripped PipeConditionKind = "buff_stripped"
	// PipeKindDebuffStripped fires when one of the player's own detrimentals
	// is dispelled off a mob: it wore off with more than two ticks left
	// alongside a dispel landing on that mob, or a second early fade on it.
	// SpellName is optional; empty matches any spell. Works from the log
	// alone, without Zeal.
	PipeKindDebuffStripped PipeConditionKind = "debuff_stripped"
)

// PipeCondition is the typed match definition for a pipe-source trigger.
// Fields are populated based on Kind — see the PipeKind* constants. JSON
// shape: { "kind": "...", "hp_threshold": 20, "spell_name": "...", ... }
type PipeCondition struct {
	Kind        PipeConditionKind `json:"kind"`
	HPThreshold int               `json:"hp_threshold,omitempty"` // PipeKindTargetHPBelow: 0–100
	SpellName   string            `json:"spell_name,omitempty"`   // PipeKindBuffLanded / PipeKindBuffFaded / *Stripped (optional)
	TargetName  string            `json:"target_name,omitempty"`  // PipeKindTargetName; optional filter for PipeKindTargetHPBelow
	Text        string            `json:"text,omitempty"`         // PipeKindPipeCommand
	// SpecialAbility is an optional PipeKindTargetHPBelow filter: an NPC
	// special ability code (see db.SpecialAbility) the target must have.
	// 0 = no filter.
	SpecialAbility int `json:"special_ability,omitempty"`
}

// Trigger is a user-defined matcher with associated actions. Today it matches
// either log lines (Source=="log", regex on Pattern) or ZealPipe events
// (Source=="pipe", typed match on PipeCondition).
type Trigger struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Enabled    bool      `json:"enabled"`
	Pattern    string    `json:"pattern"` // regexp matched against the message portion of log lines (Source=="log" only)
	Actions    []Action  `json:"actions"`
	PackName   string    `json:"pack_name"`   // display cache derived from CategoryID; never authoritative — see resolveCategoryLink
	CategoryID string    `json:"category_id"` // authoritative category link; empty means Uncategorized
	CreatedAt  time.Time `json:"created_at"`

	// Source selects which input stream the trigger matches against:
	//   "log"  (default, omitted in JSON) — Pattern regex on log lines.
	//   "pipe" — PipeCondition kind/fields matched against ZealPipe events.
	// Existing rows with no `source` column default to "log".
	Source string `json:"source,omitempty"`

	// PipeCondition is the typed match definition for Source=="pipe" triggers.
	// Kind discriminates between target_hp_below / target_name / buff_landed /
	// buff_faded / pipe_command. Empty for log-source triggers.
	PipeCondition *PipeCondition `json:"pipe_condition,omitempty"`

	// Timer integration — when TimerType is buff, detrimental, or custom, a
	// match starts a countdown timer on the corresponding overlay.
	// WornOffPattern optionally clears the timer before its natural expiry.
	TimerType         TimerType `json:"timer_type"`
	TimerDurationSecs float64   `json:"timer_duration_secs"`
	WornOffPattern    string    `json:"worn_off_pattern"`
	SpellID           int       `json:"spell_id"` // optional — 0 means not linked to a specific DB spell

	// TimerDurationCapture names a capture group ("1", "2", or a named group)
	// whose matched text supplies the timer duration dynamically — e.g. a
	// pattern capturing "6m40s" from "Vortikai sets a 6m40s timer". Accepted
	// formats: plain seconds ("400"), colon notation ("6:40", "1:02:03"), and
	// unit notation ("6m40s", "2h", "90s"). When unset, or when the captured
	// text doesn't parse, TimerDurationSecs is used as-is.
	TimerDurationCapture string `json:"timer_duration_capture,omitempty"`

	// TimerKeyCapture names a capture group ("1", "2", or a named group)
	// whose matched text becomes the spell-timer key instead of the trigger
	// name. Lets a merged trigger (one "Mez" trigger with one pattern per
	// spell, each capturing the spell name) run an independent countdown per
	// captured value — and, because the key is the real spell name, the
	// spelltimer engine's same-name dedup against the spell-landed pipeline
	// and its deferred-render mez handling keep working. The worn-off
	// pattern must capture the same value (same group number/name) for early
	// clear to find the right timer. When unset, or when the group doesn't
	// participate in the match, the trigger name is used as before.
	TimerKeyCapture string `json:"timer_key_capture,omitempty"`

	// TimerTargetCapture names a capture group ("1", "2", or a named group)
	// whose matched text is the spell/proc's target. It does two things:
	//   1. Feeds the grey "on <target>" suffix the buff/detrimental overlays
	//      render, and becomes part of the timer key so the same buff cast on
	//      several people tracks one row each (matching the spell-landed timers).
	//   2. Binds the {target}/{t} action token for that firing, so alert and
	//      TTS text can show the entity named on the matched line — a groupmate's
	//      slow victim, a weapon-proc target — which the global current-target
	//      token (the mob you're personally fighting) can't see.
	// Works for timer triggers and plain alerts alike. Use it on a pattern that
	// includes the target, e.g. capture the name in `(?P<target>[A-Za-z' ]+) is
	// ensnared\.` and set TimerTargetCapture="target". When the group doesn't
	// participate in the match (e.g. the self-cast branch of an alternation), no
	// suffix shows and {target} falls back to the current combat target.
	TimerTargetCapture string `json:"timer_target_capture,omitempty"`

	// TimerStack gives every firing of this trigger its own independent
	// timer row instead of the default behaviour of restarting/overwriting
	// the existing row of the same name — e.g. a respawn timer where killing
	// a second mob of the same name should start a second countdown, not
	// reset the first one. Only meaningful when TimerType is "custom" (the
	// API layer forces it false otherwise); the spelltimer engine caps the
	// number of simultaneously stacked rows per trigger so a misconfigured
	// pattern on a frequent log line can't spawn an unbounded overlay.
	// Default false preserves today's single-row-per-trigger behaviour.
	TimerStack bool `json:"timer_stack,omitempty"`

	// TimerRepeat restarts this trigger's custom timer each time it expires,
	// for scripted events that recur on a fixed cadence (Coirnav's final-phase
	// reinforcements every 49s, a ring war's timed waves) until the
	// WornOffPattern clears it. Each cycle starts from the previous one's
	// expiry, so a long run doesn't drift, and fade-soon TimerAlerts fire
	// again every cycle. Only meaningful when TimerType is "custom" and the
	// timer isn't stacked.
	TimerRepeat bool `json:"timer_repeat,omitempty"`
	// TimerRepeatMax caps how many times a repeating timer restarts, so a
	// missed stop line can't leave it cycling forever. 0 = the engine's
	// safety cap (see spelltimer.maxRepeatCycles).
	TimerRepeatMax int `json:"timer_repeat_max,omitempty"`

	// TimerIfIdle keeps a running timer's original deadline: while it is
	// still counting down, another match is ignored entirely — no restart,
	// no actions. The worn-off pattern, a dismiss or expiry allows the next
	// start. Unlike RefireCooldownSecs this tracks the real timer, so an
	// early reset (a wipe) can start a fresh attempt.
	//
	// TimerClearOnContextChange removes the timer on a zone change, an
	// active-character change, or a log replay starting/ending, so an event
	// timer doesn't linger into the next session.
	//
	// Both only apply to log-source, non-stacking, non-repeating custom
	// timers (see NormalizeTimerPolicy).
	TimerIfIdle               bool `json:"timer_if_idle,omitempty"`
	TimerClearOnContextChange bool `json:"timer_clear_on_context_change,omitempty"`

	// RefireCooldownSecs suppresses the trigger from firing again for this many
	// seconds after it fires. 0 (default) means fire on every match — the
	// out-of-the-box behaviour. Unlike CooldownSecs (a visible spell-recast
	// timer), this is a silent anti-spam lockout: no timer, no overlay, it just
	// gates the next fire. Tracked per-trigger (by ID), independent of captures
	// or target, matching GINA/EQNag/EQLogParser's per-trigger cooldown.
	// Fractional values (e.g. 1.5) are allowed so imports from tools that use
	// sub-second cooldowns (EQNag and friends) survive without truncation.
	RefireCooldownSecs float64 `json:"refire_cooldown_secs,omitempty"`
	// BossCasters lists the raid NPCs known to cast this trigger's spell. A
	// detrimental trigger with casters binds its timer to whichever listed
	// boss was seen logging "<boss> begins to cast a spell." shortly before
	// the land line (see bosscast.go), so each boss gets its own countdown,
	// cleared when that boss dies, and the NPC Timers tab badges it as a
	// boss cooldown. For these triggers RefireCooldownSecs is applied per
	// resolved caster instead of per trigger (default 3s when unset), so two
	// bosses casting the same spell aren't collapsed into one fire. Empty =
	// ordinary trigger, no change in behaviour.
	BossCasters []BossCaster `json:"boss_casters,omitempty"`
	// RepeatResetSecs > 0 turns on match counting for the {repeated}/{count}
	// tokens: consecutive matches no more than this many seconds apart form one
	// run (EQLogParser's "Repeated Reset Time"). Follow-up matches update the
	// existing overlay alert instead of stacking new ones. 0 = off.
	RepeatResetSecs float64 `json:"repeat_reset_secs,omitempty"`

	// CooldownSecs spawns a second timer alongside the buff/duration timer to
	// track the spell or discipline's reuse cooldown (recast_time in
	// spells_new). Counts down on the buff overlay with a " CD" suffix in the
	// label and a "ready" TTS at 1s remaining. 0 = no cooldown timer.
	// Independent of TimerType — works even when the primary trigger is an
	// overlay-only alert (Lay on Hands, Harvest, etc.).
	CooldownSecs float64 `json:"cooldown_secs,omitempty"`

	// DisplayThresholdSecs is a per-trigger override for the global buff /
	// detrimental display threshold. When > 0, the timer this trigger
	// creates is only shown in the overlay once its remaining time falls
	// at or below this value. 0 (default) means "use the global default
	// for my category"; the frontend resolves against the SpellTimer
	// settings in user config.
	DisplayThresholdSecs float64 `json:"display_threshold_secs"`

	// BarColor is an optional CSS color (e.g. "#22c55e") for this trigger's
	// timer bar, letting users color-code their overlay. Empty (default) means
	// the overlay uses its automatic category/remaining-based color, so the
	// out-of-the-box behaviour is unchanged. Carried through to the timer the
	// same way as DisplayThresholdSecs.
	BarColor string `json:"bar_color,omitempty"`

	// Characters lists the character names this trigger fires for. Empty =
	// fires for any active character (legacy + safety fallback). The frontend
	// presents this as toggleable chips in the edit modal.
	Characters []string `json:"characters"`

	// TimerAlerts are the per-trigger "fading soon" thresholds. Each entry
	// fires an audio cue (play_sound or TTS) when the timer this trigger
	// creates crosses the configured remaining-seconds value. Empty = no
	// fading notification (the timer still counts down silently).
	TimerAlerts []TimerAlert `json:"timer_alerts"`

	// ExtraPatterns are additional regexes matched alongside Pattern — the
	// trigger fires when ANY enabled pattern (primary or extra) matches, and
	// the matching pattern's capture groups substitute into the actions.
	// Each entry toggles independently in the editor. Empty = classic
	// single-pattern trigger.
	ExtraPatterns []ExtraPattern `json:"extra_patterns"`

	// ExcludePatterns are regexes that suppress the trigger when any of them
	// also match the same log line. The intended use is filtering a broad
	// primary pattern: e.g. an "incoming tell" trigger whose pattern is
	// `\w+ tells you,` excludes pet responses (, Master.') and NPC merchant
	// canned phrases (That'll be, I'll give you, etc.) so genuine player
	// tells are the only matches that fire actions. Excludes apply to extra
	// pattern matches too.
	ExcludePatterns []string `json:"exclude_patterns"`

	// DedupKey identifies the conceptual spell/discipline/skill this trigger
	// represents, independent of which class pack ships it. When two packs
	// both define a trigger with the same DedupKey (e.g. "root_landed" shared
	// by Wizard + Enchanter, or "disc_resistant_activated" shared by every
	// melee class), InstallPack skips the second one and DeleteByPack
	// re-installs from a surviving pack on uninstall. Empty = no dedup;
	// each trigger lives independently. Convention: "<slug>_<event>".
	DedupKey string `json:"dedup_key,omitempty"`

	// SourcePack records which pack this trigger was installed from, kept
	// separate from PackName (the display category) so a pack trigger can be
	// moved into a custom category and still be removed when its pack is
	// deactivated. Empty for user-authored triggers. Set only by the pack
	// install path; moves never change it.
	SourcePack string `json:"source_pack,omitempty"`

	// PackKey is the trigger's stable identity within its source pack, used
	// to match an installed row back to the shipped definition when diffing
	// pack updates — it survives both user renames (which only change Name)
	// and developer renames (set PackKey to the old name in the pack def
	// when renaming, or the rename shows as remove+add). Defaults to the
	// definition's Name at install time (see packKeyOf). Empty for
	// user-authored triggers.
	PackKey string `json:"pack_key,omitempty"`

	// SortOrder is the trigger's manual position within its category, used by
	// the Triggers page "Manual" sort mode. Lower sorts first; ties fall back
	// to CreatedAt. Set on create/move to append at the end of the target
	// category; rewritten in bulk when the user drags rows into a custom order.
	SortOrder int `json:"sort_order"`

	// Pinned keeps this trigger's timer(s) floating at the top of whichever
	// overlay they render in (buff/detrimental/custom), ahead of the normal
	// ascending-remaining-time sort. Lets raid leaders keep signature-spell
	// and boss-mechanic timers visible without them shifting down the list
	// as unrelated timers count lower. False (default) = normal sort order.
	Pinned bool `json:"pinned,omitempty"`

	// CustomGroupID selects which Custom Timers window this trigger's timer
	// appears in, when TimerType is "custom". References TimerGroup.ID.
	// Empty (default) means the original/default Custom Timers window — no
	// TimerGroup row is needed for it, so existing triggers and their saved
	// window position are unaffected. Ignored for buff/detrimental timers,
	// which always render in their single dedicated overlay.
	CustomGroupID string `json:"custom_group_id,omitempty"`
}

// timerPolicyEligible reports whether t can use TimerIfIdle /
// TimerClearOnContextChange: a log-source, non-stacking, non-repeating
// custom timer. An empty Source is the historical spelling of "log".
func (t *Trigger) timerPolicyEligible() bool {
	return (t.Source == "" || t.Source == SourceLog) && t.TimerType == TimerTypeCustom && !t.TimerStack && !t.TimerRepeat
}

// usesTimerPolicy reports whether t's timer goes through the sink's
// StartExternalWithPolicy path.
func (t *Trigger) usesTimerPolicy() bool {
	return t.timerPolicyEligible() && (t.TimerIfIdle || t.TimerClearOnContextChange)
}

// NormalizeTimerPolicy clears TimerIfIdle / TimerClearOnContextChange on a
// trigger that can't use them, so a stale flag never survives a switch to
// stacking, repeating or a non-custom timer.
func (t *Trigger) NormalizeTimerPolicy() {
	if !t.timerPolicyEligible() {
		t.TimerIfIdle = false
		t.TimerClearOnContextChange = false
	}
}

// TriggerFired is the payload of a WSEventTriggerFired WebSocket event and a
// history entry. It describes a single trigger match that occurred at runtime.
type TriggerFired struct {
	TriggerID   string    `json:"trigger_id"`
	TriggerName string    `json:"trigger_name"`
	MatchedLine string    `json:"matched_line"`
	Actions     []Action  `json:"actions"`
	FiredAt     time.Time `json:"fired_at"`
	// Test marks a fire produced by the Trigger Tester (see tester.go) rather
	// than a real log line. Still broadcast over WS so the overlay/audio can
	// preview it, but it never lands in history and never posts a Discord
	// webhook — see applyFire's opts.test.
	Test bool `json:"test,omitempty"`
	// RepeatCount is the run length (> 1) when this fire is a follow-up match
	// inside the trigger's RepeatResetSecs window; the overlay updates the
	// existing alert in place and audio/clipboard skip it.
	RepeatCount int `json:"repeat_count,omitempty"`
	// RequiresOverlay names an overlay (frontend key, e.g. "killCounter")
	// that must be open for the alert to show or speak. Set by system
	// alerts that only make sense while their overlay is in use.
	RequiresOverlay string `json:"requires_overlay,omitempty"`
}

// TriggerPack is a portable collection of triggers used for import/export and
// built-in packs.
type TriggerPack struct {
	PackName    string `json:"pack_name"`
	Description string `json:"description"`
	// Class is the EQ class index this pack targets (0=Warrior … 14=Beastlord).
	// nil means class-agnostic (e.g. GeneralTriggers, user-authored packs that
	// don't specify a class). On import, class-specific packs default their
	// Characters lists to the matching-class characters only, instead of every
	// known character. Pointer so missing-in-JSON is distinguishable from
	// explicit 0 (=Warrior).
	Class *int `json:"class,omitempty"`
	// Group sorts built-in packs on the Packs tab: "raid" for the
	// "Raid:" boss packs, empty for everything else.
	Group    string    `json:"group,omitempty"`
	Triggers []Trigger `json:"triggers"`
}

// EQ class indices used by TriggerPack.Class and character.Character.Class.
const (
	ClassWarrior      = 0
	ClassCleric       = 1
	ClassPaladin      = 2
	ClassRanger       = 3
	ClassShadowknight = 4
	ClassDruid        = 5
	ClassMonk         = 6
	ClassBard         = 7
	ClassRogue        = 8
	ClassShaman       = 9
	ClassNecromancer  = 10
	ClassWizard       = 11
	ClassMagician     = 12
	ClassEnchanter    = 13
	ClassBeastlord    = 14
)

// ClassPtr returns a pointer to the given class index, for setting
// TriggerPack.Class concisely.
func ClassPtr(c int) *int { return &c }

// ErrNotFound is returned when a requested trigger does not exist in the store.
var ErrNotFound = errors.New("trigger not found")
