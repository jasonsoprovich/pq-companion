// Package config manages the PQ Companion user configuration file.
// The config is stored as YAML at ~/.pq-companion/config.yaml and can be
// read and updated via the REST API.
package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/jasonsoprovich/pq-companion/backend/internal/apphome"
)

// Config holds all user-configurable settings.
type Config struct {
	// EQPath is the path to the EverQuest installation directory.
	// Used to locate log files and Zeal export files.
	EQPath string `yaml:"eq_path" json:"eq_path"`

	// Character is the active character name (no server suffix).
	// Used to locate the correct log file: eqlog_<Character>_pq.proj.txt
	Character string `yaml:"character" json:"character"`

	// CharacterClass is the EverQuest class index (0–14) for the active
	// character. Used to auto-select the correct class in the Spell Checklist.
	// 0=WAR 1=CLR 2=PAL 3=RNG 4=SHD 5=DRU 6=MNK 7=BRD 8=ROG 9=SHM
	// 10=NEC 11=WIZ 12=MAG 13=ENC 14=BST   -1 = not set
	CharacterClass int `yaml:"character_class" json:"character_class"`

	// ServerAddr is the HTTP listen address for the backend API.
	ServerAddr string `yaml:"server_addr" json:"server_addr"`

	// Preferences holds UI and overlay preferences.
	Preferences Preferences `yaml:"preferences" json:"preferences"`

	// Backup holds backup manager settings.
	Backup BackupSettings `yaml:"backup" json:"backup"`

	// SpellTimer holds spell timer engine settings.
	SpellTimer SpellTimerSettings `yaml:"spell_timer" json:"spell_timer"`

	// CHChain configures the Complete-Heal-chain overlay matcher.
	CHChain CHChainSettings `yaml:"ch_chain" json:"ch_chain"`

	// Combat holds combat tracker / history settings.
	Combat CombatSettings `yaml:"combat" json:"combat"`

	// DPSClassColors maps each EQ class to the bar colour the DPS meter and
	// combat-history rows render for combatants of that class. Stored as
	// CSS-style #RRGGBB hex strings so the frontend can apply them
	// verbatim. Unknown / unclassified combatants fall back to Unknown.
	DPSClassColors DPSClassColors `yaml:"dps_class_colors" json:"dps_class_colors"`

	// KillCounters holds the switches for built-in event kill counters.
	KillCounters KillCounterSettings `yaml:"kill_counters,omitempty" json:"kill_counters"`

	// OnboardingCompleted is true once the user has finished the first-launch
	// setup wizard. When false (default), the wizard is shown on app launch.
	OnboardingCompleted bool `yaml:"onboarding_completed" json:"onboarding_completed"`

	// LastSeenChangelogVersion is the app version the user last saw the
	// "what's new" popup for (or had it silently stamped on first launch).
	// The frontend shows the popup when this differs from the running app
	// version, listing every changelog entry newer than it. Empty means
	// "never stamped" — treated as a fresh install, so no popup is shown;
	// the frontend just stamps the current version instead.
	LastSeenChangelogVersion string `yaml:"last_seen_changelog_version,omitempty" json:"last_seen_changelog_version"`

	// ChangelogPopupDisabled mutes the post-update "what's new" popup when
	// the user checks "Don't show this again" (or flips the equivalent
	// Settings > Changelog toggle). Stored inverted so the zero value means
	// "popup on", matching PVPWarningDisabled's rationale.
	ChangelogPopupDisabled bool `yaml:"changelog_popup_disabled,omitempty" json:"changelog_popup_disabled"`

	// ChatRetentionDays is how many days of Chat History to keep before the
	// daily purge deletes older messages. Default 30. A negative value (e.g.
	// -1) keeps chat forever. As with Combat.RetentionDays, the YAML decoder
	// can't tell a missing field from an explicit 0, so applyDefaults treats 0
	// as "use the default"; "keep forever" is stored as -1.
	ChatRetentionDays int `yaml:"chat_retention_days" json:"chat_retention_days"`

	// RaidReplay configures the raid replay recorder (see package raidtrack).
	RaidReplay RaidReplaySettings `yaml:"raid_replay" json:"raid_replay"`

	// LogTrim configures Settings > Logs "Archive & Trim" and the large-log
	// warning threshold.
	LogTrim LogTrimSettings `yaml:"log_trim" json:"log_trim"`

	// FeatureDots backs the green "new feature" dots on sidebar items,
	// Settings tabs and overlay rows. Owned entirely by the frontend
	// (frontend/src/lib/featureRegistry.ts); the backend only persists it.
	FeatureDots FeatureDotsState `yaml:"feature_dots" json:"feature_dots"`
}

// FeatureDotsState is the persisted state for the "new feature" dots.
type FeatureDotsState struct {
	// Baseline is the app version the user had before dots were first
	// tracked (or the install version on a fresh install). Registry
	// entries newer than it get a dot. Empty means "not initialized yet".
	Baseline string `yaml:"baseline,omitempty" json:"baseline"`
	// Activated is the app version that first initialized the dots. Expiry
	// of one-time launch entries is counted from it.
	Activated string `yaml:"activated,omitempty" json:"activated"`
	// LaunchEligible is true for users who upgraded into the dot system
	// (not fresh installs), so they also see the one-time launch set.
	LaunchEligible bool `yaml:"launch_eligible,omitempty" json:"launch_eligible"`
	// Seen holds dot keys the user has cleared by visiting them.
	Seen []string `yaml:"seen,omitempty" json:"seen"`
}

// Log trim modes for LogTrimSettings.Mode.
const (
	LogTrimModeDays = "days" // keep the last KeepDays days of entries
	LogTrimModeSize = "size" // keep the newest KeepMB megabytes of the file
)

// Defaults for LogTrimSettings. 30 days matches the Chat History retention
// default and the typical backfill window; 75 MB is the long-standing
// warning threshold.
const (
	DefaultLogTrimKeepDays = 30
	DefaultLogTrimKeepMB   = 50
	DefaultLogWarnMB       = 75
)

// LogTrimSettings controls how Archive & Trim shortens the live EQ log and
// when the UI flags the log as large. Melee classes log far more lines per
// day than casters, so a fixed day window can leave a monk's log well over
// the warning threshold — size mode lets them trim by bytes instead.
type LogTrimSettings struct {
	// Mode is LogTrimModeDays or LogTrimModeSize. Empty means days.
	Mode string `yaml:"mode" json:"mode"`

	// KeepDays is how many days of entries days-mode keeps. 0 = default.
	KeepDays int `yaml:"keep_days" json:"keep_days"`

	// KeepMB is how many megabytes of the newest entries size-mode keeps.
	// 0 = default.
	KeepMB int `yaml:"keep_mb" json:"keep_mb"`

	// WarnMB is the file size above which the log is flagged as large.
	// 0 = default; a negative value disables the warning.
	WarnMB int `yaml:"warn_mb" json:"warn_mb"`

	// Auto archives and trims any character log that passes WarnMB, without
	// the user clicking Archive & Trim. It only runs while EverQuest is
	// closed (see logparser.RunAutoTrim). Off by default: it rewrites the
	// user's log files.
	Auto bool `yaml:"auto" json:"auto"`
}

// WarnBytes returns the large-log threshold in bytes, or 0 when the warning
// is disabled.
func (s LogTrimSettings) WarnBytes() int64 {
	if s.WarnMB < 0 {
		return 0
	}
	mb := s.WarnMB
	if mb == 0 {
		mb = DefaultLogWarnMB
	}
	return int64(mb) * 1024 * 1024
}

// BackupSettings configures automatic backup behaviour.
type BackupSettings struct {
	// AutoBackup enables file-watcher-triggered backups when *.ini files change.
	AutoBackup bool `yaml:"auto_backup" json:"auto_backup"`

	// Schedule controls periodic backups: "off", "hourly", or "daily".
	Schedule string `yaml:"schedule" json:"schedule"`

	// MaxBackups is the maximum number of backups to retain (0 = unlimited).
	// When exceeded, the oldest unlocked backups are deleted automatically.
	MaxBackups int `yaml:"max_backups" json:"max_backups"`

	// FileHistoryOff turns off per-file version history (spellsets,
	// bandolier, hotkeys and macros, UI layout...). History is on by default,
	// hence the inverted flag.
	FileHistoryOff bool `yaml:"file_history_off,omitempty" json:"file_history_off"`

	// FileHistoryKeep is how many versions each file keeps (0 = 30).
	FileHistoryKeep int `yaml:"file_history_keep,omitempty" json:"file_history_keep"`
}

// SpellTimerSettings configures the spell timer engine.
type SpellTimerSettings struct {
	// TrackingScope controls which spell-landed events become timers.
	//
	//	"self"       — only spells where the recipient is the active player.
	//	"cast_by_me" — every land where the active character is the caster
	//	               (default). Heuristic: a land within lastCastWindow of
	//	               our most recent EventSpellCast for the same spell name.
	//	               Filters out the noise of other players buffing each
	//	               other while still showing buffs we put on group/raid.
	//	"anyone"     — every spell that lands on a recognised target. Useful
	//	               when you want to see e.g. another enchanter's Tash on
	//	               a raid mob.
	//
	// An empty string is treated as "cast_by_me" so existing config files
	// without this field migrate to the new default.
	TrackingScope string `yaml:"tracking_scope" json:"tracking_scope"`

	// BuffDisplayThresholdSecs hides buff overlay rows whose remaining time
	// exceeds this value. 0 (default) means always show. Useful for raid
	// buff tracking where dozens of long-duration buffs would otherwise
	// drown the overlay — set to e.g. 600 to only see buffs in the last 10
	// minutes of their duration.
	BuffDisplayThresholdSecs int `yaml:"buff_display_threshold_secs" json:"buff_display_threshold_secs"`

	// DetrimDisplayThresholdSecs is the corresponding cap for the
	// Detrimental overlay. 0 (default) means always show. Detrimentals are
	// usually short-lived so the default of 0 matches existing behaviour.
	DetrimDisplayThresholdSecs int `yaml:"detrim_display_threshold_secs" json:"detrim_display_threshold_secs"`

	// CastByMeMigrationDone records that the one-time migration from the
	// old "anyone" default to "cast_by_me" has run for this config file.
	// Once true, the user's explicit "anyone" choice is preserved on load.
	CastByMeMigrationDone bool `yaml:"cast_by_me_migration_done,omitempty" json:"cast_by_me_migration_done,omitempty"`

	// ClassFilter, when true, drops buff timers whose source spell isn't
	// castable by the active character's class. Useful for hiding
	// out-of-class buffs (e.g. paladin Spiritual Purity, shaman Talisman,
	// bard songs) from a class with a long buff list of its own. Composes
	// with TrackingScope: detrimentals are always allowed regardless.
	// Defaults to false to preserve existing behaviour.
	ClassFilter bool `yaml:"class_filter,omitempty" json:"class_filter,omitempty"`

	// OnlyMyCasts, when true, drops spells that land on the player but were
	// cast by someone else (a player's buff, an NPC's DoT) (under self/cast_by_me scope; ignored under
	// anyone). Off by default: those scopes keep every spell on the player.
	OnlyMyCasts bool `yaml:"only_my_casts,omitempty" json:"only_my_casts,omitempty"`

	// TrackingMode controls whether the spell-landed pipeline creates timer
	// rows automatically or only triggers/packs do.
	//
	//	"auto"          — default. Every recognised spell-landed event creates
	//	                  a timer; triggers/packs may attach metadata
	//	                  (thresholds, fading-soon TTS) by firing on the same
	//	                  cast.
	//	"triggers_only" — the spell-landed pipeline still parses log lines
	//	                  for cast disambiguation but does NOT create timers.
	//	                  Only triggers (custom or pack-installed) produce
	//	                  rows. Best for users who want a curated overlay
	//	                  rather than full auto-coverage.
	//
	// Empty string is treated as "auto" so existing config files migrate
	// cleanly without an explicit value.
	TrackingMode string `yaml:"tracking_mode,omitempty" json:"tracking_mode,omitempty"`

	// KeepExpiredTimers, when true, keeps a buff/detrimental row in the
	// overlay after it expires — shown as an overdue count-up — instead of
	// dropping it. The row lingers until the spell is recast (refreshing the
	// timer) or the user dismisses it with the per-row X, so the overlay
	// doubles as a "buffs I still need to refresh" checklist. Off by default;
	// the standard behaviour is to remove a timer the moment it expires.
	KeepExpiredTimers bool `yaml:"keep_expired_timers,omitempty" json:"keep_expired_timers"`

	// BuffExpiredKeepMins / DetrimExpiredKeepMins cap how long a kept-expired
	// row lingers as an overdue reminder before the engine drops it, for the
	// Buff and Detrimental overlays respectively. 0 (the default) means
	// DefaultExpiredKeepMins. Only consulted when KeepExpiredTimers is on.
	BuffExpiredKeepMins   int `yaml:"buff_expired_keep_mins,omitempty" json:"buff_expired_keep_mins,omitempty"`
	DetrimExpiredKeepMins int `yaml:"detrim_expired_keep_mins,omitempty" json:"detrim_expired_keep_mins,omitempty"`

	// ExpiredKeepOverrides gives individual spells (by name, case-insensitive)
	// their own linger time in minutes, taking precedence over the Buff /
	// Detrimental caps above — e.g. keep expired raid buffs for 30 minutes
	// but drop a short refresh-or-forget buff like Quiescence after 1. A value
	// of 0 drops that spell's timer as soon as it expires, as if
	// KeepExpiredTimers were off for it. Keyed by name for the same reason as
	// Preferences.DetrimSpellOverrides: rank variants share a name.
	ExpiredKeepOverrides map[string]int `yaml:"expired_keep_overrides,omitempty" json:"expired_keep_overrides,omitempty"`

	// TimerBarFill controls the timer overlay row's bar fill: "" / "faded"
	// (the default ~15% tint), "solid" (a stronger ~55% fill), "none" (no
	// fill — just the countdown text on the transparent overlay), or
	// "custom" (use the exact percentage in TimerBarFillPct instead of a
	// preset). Purely cosmetic and resolved in the frontend; the engine
	// ignores it.
	TimerBarFill string `yaml:"timer_bar_fill,omitempty" json:"timer_bar_fill,omitempty"`

	// TimerBarFillPct is the bar fill opacity as a percentage (0-100), used
	// only when TimerBarFill == "custom". Lets a user fine-tune between the
	// three presets instead of being locked to 15/55/0. Frontend-only.
	TimerBarFillPct int `yaml:"timer_bar_fill_pct,omitempty" json:"timer_bar_fill_pct,omitempty"`

	// HideOtherCharacterTimers, when true, hides buff/detrimental overlay
	// rows whose CasterCharacter (the character active when the timer was
	// created) doesn't match the currently active character. Rows with no
	// recorded caster (older timers, or ones created before a character
	// context was known) are always shown. This is purely a display filter:
	// switching characters never clears or prunes the underlying timer map —
	// that's deliberate (see TrackingScope's alt-swap/crash-recovery
	// rationale) — so switching back to the casting character brings hidden
	// rows right back. Off by default to preserve existing behaviour.
	HideOtherCharacterTimers bool `yaml:"hide_other_character_timers,omitempty" json:"hide_other_character_timers,omitempty"`

	// TimerNameFontSize / TimerTimeFontSize / TimerRowPadding override the
	// timer overlay row's spell-name font size, countdown font size, and
	// vertical row padding (in px). 0 (default) means "use the built-in
	// default" (12 / 11 / 3). Frontend-only; the engine never reads them.
	TimerNameFontSize int `yaml:"timer_name_font_size,omitempty" json:"timer_name_font_size,omitempty"`
	TimerTimeFontSize int `yaml:"timer_time_font_size,omitempty" json:"timer_time_font_size,omitempty"`
	TimerRowPadding   int `yaml:"timer_row_padding,omitempty" json:"timer_row_padding,omitempty"`

	// TimerBarStackFromBottom reverses the timer overlay row order so new
	// rows stack upward from the bottom of the window instead of downward
	// from underneath the header. Off by default — most users expect the
	// header-then-rows-below layout. Frontend-only; the engine never reads
	// it.
	TimerBarStackFromBottom bool `yaml:"timer_bar_stack_from_bottom,omitempty" json:"timer_bar_stack_from_bottom,omitempty"`

	// TimerBarUrgentTextWhite, when true, keeps the spell-name/countdown
	// text white instead of switching to red once a timer drops under 20%
	// remaining (legibility preference). Off by default (red is the
	// long-standing look). Frontend-only; the engine never reads it.
	TimerBarUrgentTextWhite bool `yaml:"timer_bar_urgent_text_white,omitempty" json:"timer_bar_urgent_text_white,omitempty"`

	// TimerShowSeconds, when true, formats buff/detrimental timer countdowns
	// as minutes and seconds (e.g. "4m 32s") instead of the default
	// rounded-up minutes-only display ("5m"). Off by default. Frontend-only;
	// the engine never reads it.
	TimerShowSeconds bool `yaml:"timer_show_seconds,omitempty" json:"timer_show_seconds,omitempty"`

	// TimerRowControlsAlwaysShow, when true, keeps each timer row's mute /
	// hide / remove buttons permanently visible. Off by default: they appear
	// only while the row is hovered. Frontend-only; the engine never reads it.
	TimerRowControlsAlwaysShow bool `yaml:"timer_row_controls_always_show,omitempty" json:"timer_row_controls_always_show,omitempty"`
}

// DPSClassColors holds the user-customisable bar colours for the DPS meter
// and combat history rows. One hex value per EQ class plus an Unknown
// fallback for combatants whose class can't be resolved.
type DPSClassColors struct {
	Warrior      string `yaml:"warrior" json:"warrior"`
	Cleric       string `yaml:"cleric" json:"cleric"`
	Paladin      string `yaml:"paladin" json:"paladin"`
	Ranger       string `yaml:"ranger" json:"ranger"`
	ShadowKnight string `yaml:"shadow_knight" json:"shadow_knight"`
	Druid        string `yaml:"druid" json:"druid"`
	Monk         string `yaml:"monk" json:"monk"`
	Bard         string `yaml:"bard" json:"bard"`
	Rogue        string `yaml:"rogue" json:"rogue"`
	Shaman       string `yaml:"shaman" json:"shaman"`
	Necromancer  string `yaml:"necromancer" json:"necromancer"`
	Wizard       string `yaml:"wizard" json:"wizard"`
	Magician     string `yaml:"magician" json:"magician"`
	Enchanter    string `yaml:"enchanter" json:"enchanter"`
	Beastlord    string `yaml:"beastlord" json:"beastlord"`
	Unknown      string `yaml:"unknown" json:"unknown"`
}

// DefaultDPSClassColors is the seeded palette new installs (and any field
// that's been left blank on an existing config) fall back to.
func DefaultDPSClassColors() DPSClassColors {
	return DPSClassColors{
		Warrior:      "#C79C6E",
		Cleric:       "#FFFFFF",
		Paladin:      "#F58CBA",
		Ranger:       "#ABD473",
		ShadowKnight: "#C41F3B",
		Druid:        "#FF7D0A",
		Monk:         "#00FF96",
		Bard:         "#8A47E8",
		Rogue:        "#FFF569",
		Shaman:       "#0070DE",
		Necromancer:  "#9482C9",
		Wizard:       "#40ED57",
		Magician:     "#69CCF0",
		Enchanter:    "#ED5CE5",
		Beastlord:    "#03B78A",
		Unknown:      "#B2B2B2",
	}
}

// RaidReplaySettings configures raid replay recording.
type RaidReplaySettings struct {
	// Disabled stops recording. Stored inverted so the zero value means on.
	Disabled bool `yaml:"disabled,omitempty" json:"disabled"`
	// RetentionDays is how many days of recordings to keep. Same convention
	// as ChatRetentionDays: 0 means the default (30), negative keeps them
	// forever.
	RetentionDays int `yaml:"retention_days" json:"retention_days"`
}

// CombatSettings configures the combat tracker and persisted fight history.
type CombatSettings struct {
	// RetentionDays is the number of days of combat history to keep in
	// user.db. Fights older than this are pruned on startup and once per
	// hour. 0 (or negative) disables pruning entirely. Default 30 — covers
	// the common "let me see last week's raid" case without growing the DB
	// beyond a few MB for normal use.
	RetentionDays int `yaml:"retention_days" json:"retention_days"`

	// FightTimeoutSeconds is the inactivity window, in seconds, after which an
	// active fight that has recorded damage is archived and dropped from the
	// live meter. This is now the primary way a parse ends: zoning and player
	// death no longer force-clear fights (a wizard who zones to drop aggro, or
	// dies and gets rezzed, keeps the same parse), so the encounter ends only
	// on the mob's death, the user's manual discard, or this timeout. Raid-
	// scale encounters still use at least the built-in raid window even when
	// this is set lower, since raid bosses have long mechanic-driven lulls.
	// 0 (or missing) means "use the default" (60) — long enough to survive a
	// zone-out / run-back cycle without splitting the fight.
	FightTimeoutSeconds int `yaml:"fight_timeout_seconds" json:"fight_timeout_seconds"`
}

// DefaultFightTimeoutSeconds is the inactivity window applied to an active
// fight (with damage) when the user hasn't set one. Bumped past the old hard-
// coded 30s so a zone round-trip to drop aggro keeps the parse alive.
const DefaultFightTimeoutSeconds = 60

// TrackingScope* are the canonical values for SpellTimerSettings.TrackingScope.
const (
	TrackingScopeSelf     = "self"
	TrackingScopeCastByMe = "cast_by_me"
	TrackingScopeAnyone   = "anyone"
)

// TrackingMode* are the canonical values for SpellTimerSettings.TrackingMode.
const (
	TrackingModeAuto         = "auto"
	TrackingModeTriggersOnly = "triggers_only"
)

// Map styles, mirrored by MapRenderMode in the renderer.
const (
	MapStyleOutline  = "outline"
	MapStyleDetailed = "detailed"
	// MapStyleExternal is a map pack in the player's own EQ folder. Stored like
	// any other choice, but the renderer falls back when no pack is installed —
	// a pack can be deleted between launches, and the setting must not strand
	// the map on a source that is gone.
	MapStyleExternal = "external"
)

// Preferences holds optional UI and overlay settings.
// RollSavedProfile is a named custom Roll Tracker grouping profile. The
// profile body mirrors rolltracker.RollProfile field for field (the config
// package can't import rolltracker); the frontend validates it before saving.
// GettingStartedState is the Getting Started checklist's persisted
// milestones. Timestamps are RFC 3339; empty means not reached yet.
type GettingStartedState struct {
	// LogSeenAt is set the first time setup health sees fresh log
	// activity, so "logging is on" stays ticked while EQ is closed.
	LogSeenAt string `yaml:"log_seen_at,omitempty" json:"log_seen_at,omitempty"`
	// UsedSearchAt is set the first time the user opens Ctrl+K search.
	UsedSearchAt string `yaml:"used_search_at,omitempty" json:"used_search_at,omitempty"`
	// ZealSkipped marks the optional Zeal step as skipped.
	ZealSkipped bool `yaml:"zeal_skipped,omitempty" json:"zeal_skipped,omitempty"`
	// Dismissed hides the checklist pill even if items remain.
	Dismissed bool `yaml:"dismissed,omitempty" json:"dismissed,omitempty"`
}

type RollSavedProfile struct {
	Name    string          `yaml:"name" json:"name"`
	Mode    string          `yaml:"mode" json:"mode"`
	Scheme  string          `yaml:"scheme,omitempty" json:"scheme,omitempty"`
	Divisor int             `yaml:"divisor,omitempty" json:"divisor,omitempty"`
	Tiers   []RollSavedTier `yaml:"tiers,omitempty" json:"tiers,omitempty"`
}

// RollSavedTier mirrors rolltracker.ProfileTier.
type RollSavedTier struct {
	Match int    `yaml:"match" json:"match"`
	Label string `yaml:"label" json:"label"`
}

// KillCounterSettings switches built-in event kill counters. Stored as "off"
// so the zero value (every existing config) tracks every event.
type KillCounterSettings struct {
	// AutoOff is the master switch: no built-in event counter runs.
	AutoOff bool `yaml:"auto_off,omitempty" json:"auto_off"`
	// DisabledPresets lists preset keys switched off.
	DisabledPresets []string `yaml:"disabled_presets,omitempty" json:"disabled_presets"`
	// AlertMode decides when built-in counters call out milestones on the
	// Trigger Alerts overlay and TTS: "" (default) only while the Kill
	// Counters overlay is open, "always", or "off". Counters the user made
	// always alert as they're set.
	AlertMode string `yaml:"alert_mode,omitempty" json:"alert_mode"`
}

type Preferences struct {
	// OverlayOpacity is the transparency of overlay windows (0.0–1.0).
	OverlayOpacity float64 `yaml:"overlay_opacity" json:"overlay_opacity"`

	// MapStyle is the map drawing every surface opens in: "outline",
	// "detailed", or "external" for a map pack installed in the EQ folder.
	//
	// A stored preference rather than session state, because the right answer
	// is a matter of taste that does not change from zone to zone, and having
	// to reselect it on every launch is the kind of small friction that makes
	// a feature feel unfinished. Empty means the built-in default.
	MapStyle string `yaml:"map_style,omitempty" json:"map_style"`

	// MapPOIIgnoreZFade keeps map POI pins (zone lines, succor points, etc.)
	// drawn at full opacity regardless of the depth window, instead of fading
	// them along with geometry outside the focused height range.
	//
	// Off by default, matching the fade behaviour every surface already had.
	// Requested on Discord: Zeal's own map fades zone lines and succor points
	// along with everything else as you move between elevations, which loses
	// the one thing you'd want visible from any height — a way out.
	MapPOIIgnoreZFade bool `yaml:"map_poi_ignore_zfade,omitempty" json:"map_poi_ignore_zfade"`

	// MapShowGroup draws a faint secondary arrow for each in-zone groupmate on
	// the live map, from Zeal's MsgGroup positions (v1.4.6+, or any Zeal that
	// emits the group message with per-member loc). ON by default. NOT
	// omitempty: this defaults true, so an explicit "off" has to survive a
	// round-trip through the YAML file — omitempty would drop it and defaults()
	// would flip it back on next launch.
	MapShowGroup bool `yaml:"map_show_group" json:"map_show_group"`

	// OverlayFadeEnabled fades overlay chrome (background, border, title
	// bar) to fully transparent a few seconds after the cursor leaves an
	// overlay window, leaving only the content (timer bars, NPC stats)
	// visible. Hovering the overlay restores OverlayOpacity instantly.
	// Off by default.
	OverlayFadeEnabled bool `yaml:"overlay_fade_enabled,omitempty" json:"overlay_fade_enabled"`

	// OverlayFadeDelaySecs is how long after the cursor leaves an overlay
	// window the chrome fade kicks in, in seconds. Only meaningful while
	// OverlayFadeEnabled is on. 0 is treated as the default (2.5) by the
	// client, mirroring the ZoomFactor convention.
	OverlayFadeDelaySecs float64 `yaml:"overlay_fade_delay_secs,omitempty" json:"overlay_fade_delay_secs"`

	// PVPWarningDisabled mutes the sound + on-screen warning fired when a
	// PVP-flagged player shows up in a /who or joins the group. Stored
	// inverted so the zero value means "warning on" — flagging a player is
	// already opt-in, so the warning defaults to enabled without needing a
	// default-true migration in applyDefaults. Flags in the tracker are
	// unaffected; only the alert is muted.
	PVPWarningDisabled bool `yaml:"pvp_warning_disabled,omitempty" json:"pvp_warning_disabled"`

	// MinimizeToTray controls whether closing the main window hides to tray.
	MinimizeToTray bool `yaml:"minimize_to_tray" json:"minimize_to_tray"`

	// HighContrast raises the contrast of muted text and borders for
	// readability on high-resolution displays (issue #130). Off by default.
	HighContrast bool `yaml:"high_contrast,omitempty" json:"high_contrast"`

	// ZoomFactor scales the entire main window via Electron's zoom (like a
	// browser Ctrl+/Ctrl-), for readability on high-resolution displays
	// (issue #130). 1.0 = 100% (default). 0 is treated as 1.0 by the client.
	ZoomFactor float64 `yaml:"zoom_factor,omitempty" json:"zoom_factor"`

	// OverlayZoomFactors scales individual popout overlay windows via the same
	// Electron zoom, keyed by canonical overlay name (see frontend
	// lib/overlays.ts). Lets the NPC info / timer / meter overlays be sized
	// independently of the main window for different play resolutions. Missing
	// keys / 0 are treated as 1.0 (100%) by the client.
	OverlayZoomFactors map[string]float64 `yaml:"overlay_zoom_factors,omitempty" json:"overlay_zoom_factors"`

	// OverlayIdleCollapse folds popout overlays to their title bar after they
	// have had nothing to show for a while. Seconds of idleness, keyed by
	// window key (overlay name or customTimer:<groupId>); missing or 0 = off.
	OverlayIdleCollapse map[string]int `yaml:"overlay_idle_collapse,omitempty" json:"overlay_idle_collapse"`

	// OverlayFitHeight shrinks a popout's window to its rows, never past the
	// height the user set, keyed by window key; missing or false = off.
	OverlayFitHeight map[string]bool `yaml:"overlay_fit_height,omitempty" json:"overlay_fit_height"`

	// ParseCombatLog enables real-time combat log parsing.
	ParseCombatLog bool `yaml:"parse_combat_log" json:"parse_combat_log"`

	// OverlayDPSEnabled controls whether the DPS floating overlay is shown.
	OverlayDPSEnabled bool `yaml:"overlay_dps_enabled" json:"overlay_dps_enabled"`

	// OverlayHPSEnabled controls whether the HPS floating overlay is shown.
	OverlayHPSEnabled bool `yaml:"overlay_hps_enabled" json:"overlay_hps_enabled"`

	// OverlayEntityLinksEnabled makes entity rows in overlay windows (e.g. the
	// NPC info overlay's loot items and castable spells) clickable links that
	// focus the main window and open that item/spell in the database explorer.
	// On by default; users who don't want a click pulling focus out of the game
	// can turn it off, leaving those rows as plain text. Not omitempty so the
	// default-true value survives a round-trip once written, matching
	// minimize_to_tray.
	OverlayEntityLinksEnabled bool `yaml:"overlay_entity_links_enabled" json:"overlay_entity_links_enabled"`

	// MasterVolume scales every trigger / event / timer alert sound and TTS
	// utterance multiplicatively on top of its per-action volume. Stored as
	// 0–100 (percent); the frontend converts to 0.0–1.0 at playback time.
	// 100 = no dampening (default), 0 = mute everything.
	MasterVolume int `yaml:"master_volume" json:"master_volume"`

	// AudioOutputDeviceID routes every trigger / alert sound and TTS
	// utterance to a specific output device (a Chromium audiooutput
	// deviceId) instead of the Windows default — e.g. alerts in the headset
	// while the game plays on speakers. Empty = system default (the
	// pre-existing behaviour). AudioOutputDeviceLabel is the device's name at
	// selection time, used to re-find it if the id changes and to show the
	// choice while the device is unplugged. Default-voice TTS reaches the
	// device by rendering through internal/sapitts.
	AudioOutputDeviceID    string `yaml:"audio_output_device_id,omitempty" json:"audio_output_device_id"`
	AudioOutputDeviceLabel string `yaml:"audio_output_device_label,omitempty" json:"audio_output_device_label"`

	// DefaultTTSVoice is the voice used for any text_to_speech alert whose
	// own voice field is empty ("App default" in the editor). It names a
	// SpeechSynthesisVoice on the user's machine; the frontend resolves it at
	// playback time. Empty = the OS default voice (pre-existing behaviour).
	DefaultTTSVoice string `yaml:"default_tts_voice,omitempty" json:"default_tts_voice"`

	// TTSRate is the global speaking rate for every text_to_speech alert,
	// multiplying the voice's normal speed: 1.0 = normal, higher = faster,
	// lower = slower. The frontend applies it as SpeechSynthesisUtterance.rate
	// and clamps to 0.5–2.0 (the range the Settings slider exposes). 0 or
	// unset falls back to 1.0 at playback time, so existing configs speak at
	// normal speed. Global, not per-trigger.
	TTSRate float64 `yaml:"tts_rate,omitempty" json:"tts_rate"`

	// TTSPronunciations is the global "phonetic transforms" list: whole-word
	// replacements applied to every spoken alert before it is spoken, for
	// every voice engine (see tts_pronunciations.go). Normalized on load and
	// on every save. Empty = feature off. The JSON form is always present
	// (null when empty) so the Settings page can clear the list: the update
	// handler decodes over the current config, so an omitted field would
	// keep the old list.
	TTSPronunciations []TTSPronunciation `yaml:"tts_pronunciations,omitempty" json:"tts_pronunciations"`

	// TriggerAudioCooldownSecs rate-limits repeat audio alerts from the SAME
	// trigger: after a trigger plays a sound or TTS, further audio from that
	// same trigger is suppressed for this many seconds. It collapses rapid
	// same-trigger bursts (e.g. an AE mez wearing off several mobs at once →
	// one alert instead of five) without touching the overlay-text, history,
	// or spell-timer pipelines — those still fire per match. Applied per
	// trigger id in the frontend audio engine (useAudioEngine). 0 (default)
	// disables it: every fire plays, the pre-existing behaviour. Experimental
	// and self-contained — removing the feature means deleting this field, the
	// audio-engine gate, and the Settings input.
	TriggerAudioCooldownSecs float64 `yaml:"trigger_audio_cooldown_secs,omitempty" json:"trigger_audio_cooldown_secs"`

	// DefaultOverlayPosition anchors trigger overlay_text alerts that have no
	// per-trigger pinned position at a fixed on-screen point (alerts stack
	// downward from it). Coordinates are window-local pixels on the trigger
	// overlay's chosen monitor, same space as trigger.ActionPosition. Nil =
	// the pre-existing behaviour (centered stack).
	DefaultOverlayPosition *OverlayPosition `yaml:"default_overlay_position,omitempty" json:"default_overlay_position,omitempty"`

	// DefaultOverlayTextColor / GlowColor / FontFamily / FontSize style every
	// trigger overlay_text alert whose own action leaves the matching field
	// unset ("App default" in the editor). Per-action values always win. Zero
	// values mean "no global default" and fall back to the renderer built-ins
	// (white text, glow derived from the text color, system-ui, 20px), which
	// is exactly the pre-existing look — so upgrading users see no change and
	// no migration is needed.
	DefaultOverlayTextColor  string `yaml:"default_overlay_text_color,omitempty" json:"default_overlay_text_color"`
	DefaultOverlayGlowColor  string `yaml:"default_overlay_glow_color,omitempty" json:"default_overlay_glow_color"`
	DefaultOverlayFontFamily string `yaml:"default_overlay_font_family,omitempty" json:"default_overlay_font_family"`
	DefaultOverlayFontSize   int    `yaml:"default_overlay_font_size,omitempty" json:"default_overlay_font_size"`
	// DefaultOverlayTextAlign is the fallback anchor/text alignment ("left",
	// "center", "right") for every overlay_text alert whose own Align is
	// unset. Also drives which edge of the unpinned alert stack anchors at
	// DefaultOverlayPosition. Empty = "left", the pre-existing behaviour.
	DefaultOverlayTextAlign string `yaml:"default_overlay_text_align,omitempty" json:"default_overlay_text_align"`

	// CustomTimerAlert is the default audio cue attached to manually-added
	// Custom Timer countdowns. When Enabled, the Custom Timers overlay's
	// quick-add form arms a fading-soon alert on each new timer (the player
	// can toggle it off per timer with the bell button). Trigger-driven
	// custom timers carry their own alerts and are unaffected. Nil/omitted by
	// default — manual timers stay silent as before. A pointer so an unset
	// field is dropped from JSON entirely; a zero struct would otherwise
	// serialize with an empty Type and read client-side as a misconfigured
	// alert instead of "not configured".
	CustomTimerAlert *TimerAlertPref `yaml:"custom_timer_alert,omitempty" json:"custom_timer_alert,omitempty"`

	// RespawnAlert announces NPC respawns: when Enabled, an audio cue fires as
	// each respawn timer crosses Seconds remaining (0 = at "POP"). Applies to
	// every auto-generated respawn timer; there is no per-timer toggle since
	// they aren't added by hand. Nil/omitted (disabled) by default; pointer for
	// the same reason as CustomTimerAlert.
	RespawnAlert *TimerAlertPref `yaml:"respawn_alert,omitempty" json:"respawn_alert,omitempty"`

	// RespawnPinHandoff makes a popped, pinned respawn timer pass its pin to
	// the next kill at the same spot (proximity via the Zeal pipe, else same
	// name). Off by default: the match is a guess — spawn ids rotate and
	// placeholders spawn different mobs — so it can pin the wrong mob.
	RespawnPinHandoff bool `yaml:"respawn_pin_handoff,omitempty" json:"respawn_pin_handoff"`

	// DetrimTimerAlert is the default "fading soon" audio cue applied to every
	// auto-detected Detrimental-overlay timer (debuff/dot/mez/stun) that has no
	// alert of its own. The spell-timer engine creates these timers straight
	// from cast/land log lines on ANY mob — raid target or not — so without
	// this, only timers built through a trigger's own "From spell…" seeded
	// alert ever made sound (users had to build a trigger just to hear their
	// mez was about to break). Trigger-driven detrimental timers keep their own
	// TimerAlerts and are unaffected. Nil/omitted by default: native timers
	// stay silent as before. Pointer for the same reason as CustomTimerAlert.
	DetrimTimerAlert *TimerAlertPref `yaml:"detrim_timer_alert,omitempty" json:"detrim_timer_alert,omitempty"`

	// DetrimSpellOverrides lists detrimental spells (by name, case-insensitive)
	// that should not behave like every other native Detrimental timer:
	//   "mute" — keep the timer but skip the DetrimTimerAlert cue for it
	//   "hide" — never create the timer at all (no bar, no alert)
	// Keyed by name rather than id because a spell's rank variants share a name
	// and the log only gives us the name. Trigger-driven timers are unaffected —
	// a trigger's own alerts are the user's explicit choice.
	DetrimSpellOverrides map[string]string `yaml:"detrim_spell_overrides,omitempty" json:"detrim_spell_overrides,omitempty"`

	// MetronomeStartAlert fires an audio cue when the CH Metronome's personal
	// countdown starts (the watched chain slot ahead of you calls its cast).
	// MetronomeCastAlert fires when the countdown reaches "cast now". Both are
	// independent, nil/omitted (disabled) by default, and — like
	// CustomTimerAlert/RespawnAlert — read and fired entirely by the frontend;
	// the backend only persists the fields.
	MetronomeStartAlert *TimerAlertPref `yaml:"metronome_start_alert,omitempty" json:"metronome_start_alert,omitempty"`
	MetronomeCastAlert  *TimerAlertPref `yaml:"metronome_cast_alert,omitempty" json:"metronome_cast_alert,omitempty"`

	// DeveloperMode reveals the Developer tab in the Settings page, which
	// hosts power-user tools (SQL sandbox, schema viewer). Toggled in-app
	// via the Ctrl+Shift+D shortcut while the Settings page is focused.
	// Off by default so casual users don't stumble into raw-DB territory.
	DeveloperMode bool `yaml:"developer_mode,omitempty" json:"developer_mode"`

	// DebugLogging raises the backend log level from Info to Debug, writing
	// verbose diagnostics (log-file reads/offsets, trigger matches, duplicate-
	// line guard drops, …) to ~/.pq-companion/logs/server.log. Off by default
	// to keep the log readable; users turn it on from Settings → Advanced →
	// Diagnostics when reproducing an intermittent issue, then hand back the
	// log. Applied to applog at startup and on every config save (no restart).
	DebugLogging bool `yaml:"debug_logging,omitempty" json:"debug_logging"`

	// ThreatHatemodPct is a MANUAL hate modifier, as a signed percentage, that the
	// Threat Meter adds to its spell- and heal-hate. The Spell Casting Subtlety AA
	// is now auto-detected from the character's trained AAs, so this is for sources
	// the logs/DB can't reveal (e.g. hate-reduction gear) — leave it 0 unless you
	// have such an effect, and do NOT re-enter Spell Casting Subtlety here.
	ThreatHatemodPct int `yaml:"threat_hatemod_pct,omitempty" json:"threat_hatemod_pct"`

	// RaidThreatEnabled controls the raid-estimate mode of the Threat Meter (a
	// per-mob, per-player ESTIMATED hate view derived from observed damage).
	// Experimental and OFF by default: it carries the DPS meter's accuracy
	// limits plus threat-specific blind spots (DoTs/heals/taunts/out-of-range),
	// which mislead in many raid setups. Gated behind a Developer-tab flag —
	// enabling it there adds the Solo/Raid toggle to the Threat overlay and the
	// per-class/player tuning card in Settings > Overlays.
	RaidThreatEnabled bool `yaml:"raid_threat_enabled,omitempty" json:"raid_threat_enabled"`

	// RaidThreatMigratedOff marks the one-time migration that turned the raid-
	// estimate threat mode off (it previously defaulted on) when it became an
	// experimental, Developer-tab-gated feature. The marker keeps the migration
	// from re-disabling a user who deliberately re-enables raid mode.
	RaidThreatMigratedOff bool `yaml:"raid_threat_migrated_off,omitempty" json:"raid_threat_migrated_off,omitempty"`

	// RaidThreatClassMods is the per-class hate adjustment (class name → signed
	// percent) the raid-estimate view applies to a player's observed damage, to
	// offset hate sources logs can't see (a tank's disciplines/+hate gear).
	// A present entry (including 0) overrides the built-in default, which is 0
	// for every class — the tank-undercount problem is instead handled by
	// modelling taunt directly (see raidthreat.Assembler.applyTaunt) rather
	// than a blanket boost. This knob remains for users who want to
	// approximate a known aggro-mod gear/AA setup by hand. May be nil/omitted.
	RaidThreatClassMods map[string]int `yaml:"raid_threat_class_mods,omitempty" json:"raid_threat_class_mods,omitempty"`

	// RaidThreatPlayerMods is an optional per-player hate adjustment (player
	// name → signed percent) added on top of the class mod, for known cases
	// (e.g. a player running a hate-amp buff). May be nil/omitted.
	RaidThreatPlayerMods map[string]int `yaml:"raid_threat_player_mods,omitempty" json:"raid_threat_player_mods,omitempty"`

	// NPCOverlayDashboardSections controls which optional sections of the
	// NPC overlay are visible in the dashboard panel. Name, zone, pet
	// owner, raid/rare badges, and the HP bar are always shown regardless
	// of these toggles.
	NPCOverlayDashboardSections NPCOverlaySections `yaml:"npc_overlay_dashboard_sections" json:"npc_overlay_dashboard_sections"`

	// NPCOverlayPopoutSections is the same toggle set applied to the
	// floating popout overlay window, so users can run a denser surface
	// in one place and a sparser one in the other.
	NPCOverlayPopoutSections NPCOverlaySections `yaml:"npc_overlay_popout_sections" json:"npc_overlay_popout_sections"`

	// NPCOverlayHiddenItems lists individual NPC overlay items (single chips
	// and special-ability badges) to hide on both surfaces, by key — e.g.
	// "ability.10" (Magical Attack), "combat.atk", "resists.pr". Sections stay
	// governed by the toggles above; this trims inside them. Empty = show all.
	NPCOverlayHiddenItems []string `yaml:"npc_overlay_hidden_items,omitempty" json:"npc_overlay_hidden_items,omitempty"`

	// NPCOverlayHiddenItemsByCharacter overrides NPCOverlayHiddenItems for a
	// specific character (lowercased name → hidden keys). A present key — even
	// with an empty list — means that character uses its own list instead of
	// the global one. Frontend-only; the engine never reads it.
	NPCOverlayHiddenItemsByCharacter map[string][]string `yaml:"npc_overlay_hidden_items_by_character,omitempty" json:"npc_overlay_hidden_items_by_character,omitempty"`

	// NPCFactionSectionMigrationDone marks that the one-time migration which
	// turns the (later-added) Faction section on for pre-existing configs has
	// run. Without it, configs saved before the Faction field existed would
	// deserialize Faction=false and never show the new section even though it
	// defaults on for fresh installs. See applyDefaults.
	NPCFactionSectionMigrationDone bool `yaml:"npc_faction_section_migration_done,omitempty" json:"npc_faction_section_migration_done"`

	// NPCSpellsSectionMigrationDone marks that the one-time migration which turns
	// the (later-added) Spells & Abilities section — and its sub-toggles — on for
	// pre-existing configs has run. Same rationale as the Faction marker above:
	// a bool can't distinguish "missing" from an explicit false, so without this
	// upgrading users would never see the new section. See applyDefaults.
	NPCSpellsSectionMigrationDone bool `yaml:"npc_spells_section_migration_done,omitempty" json:"npc_spells_section_migration_done"`

	// NPCBehaviorSectionMigrationDone marks that the one-time migration which
	// turns the (later-added) Behavior section on for pre-existing configs has
	// run. Same rationale as the Faction and Spells markers above.
	NPCBehaviorSectionMigrationDone bool `yaml:"npc_behavior_section_migration_done,omitempty" json:"npc_behavior_section_migration_done"`

	// NPCDistanceSectionMigrationDone marks that the one-time migration which
	// turns the (later-added) Distance readout on for pre-existing configs has
	// run. Same rationale as the markers above.
	NPCDistanceSectionMigrationDone bool `yaml:"npc_distance_section_migration_done,omitempty" json:"npc_distance_section_migration_done"`

	// NPCSectionsHiddenMigrationDone marks that section visibility has moved
	// from the two NPCOverlaySections structs into the hidden-items lists as
	// "section.<id>" keys (prefixed "dashboard:" / "popout:" when hidden on
	// one surface only), so sections can be per character like items. After
	// it runs both structs are all-true and the lists are the source of
	// truth. See migrateNPCSectionsToHidden.
	NPCSectionsHiddenMigrationDone bool `yaml:"npc_sections_hidden_migration_done,omitempty" json:"npc_sections_hidden_migration_done"`

	// NPCOverlayCastRange is the spell range (game units) the NPC overlay's
	// distance readout is coloured against: green within it, yellow in its
	// last 10%, red beyond. The player enters their effective range — focus
	// effects and AAs that extend range aren't applied automatically. <= 0
	// is normalised to 200, the range of most nukes and debuffs.
	NPCOverlayCastRange int `yaml:"npc_overlay_cast_range" json:"npc_overlay_cast_range"`

	// NPCOverlayRangedRange is an optional second range (e.g. a bow's) shown
	// alongside the cast range on the distance readout. 0 = off.
	NPCOverlayRangedRange int `yaml:"npc_overlay_ranged_range" json:"npc_overlay_ranged_range"`

	// NPCOverlayRangesManual makes the overlay use the two ranges above as
	// typed. Off (the default), it works them out from the active character's
	// gear instead (GET /api/characters/{id}/ranges) and the fields above are
	// only the fallback when that's unavailable.
	NPCOverlayRangesManual bool `yaml:"npc_overlay_ranges_manual,omitempty" json:"npc_overlay_ranges_manual"`

	// NPCRangesAutoMigrationDone marks the one-time switch to automatic
	// ranges: configs that already had custom ranges keep them as manual.
	NPCRangesAutoMigrationDone bool `yaml:"npc_ranges_auto_migration_done,omitempty" json:"npc_ranges_auto_migration_done"`

	// NPCOverlayTagStyle customises the NPC overlay's special-ability badge
	// colours on both surfaces. Zero value = built-in category colours.
	// Frontend-only; the engine never reads it.
	NPCOverlayTagStyle NPCOverlayTagStyle `yaml:"npc_overlay_tag_style,omitempty" json:"npc_overlay_tag_style"`

	// NPCOverlaySectionOrder is the Stats-view section order on both NPC
	// overlay surfaces, by section id ("identity", "combat", "behavior",
	// "resists", "attributes", "special_abilities", "spells", "faction").
	// Missing ids keep their default slot after the listed ones; empty =
	// built-in order. Frontend-only.
	NPCOverlaySectionOrder []string `yaml:"npc_overlay_section_order,omitempty" json:"npc_overlay_section_order"`

	// NPCOverlayTagOrder lists special-ability codes to show first, in order,
	// on both surfaces; unlisted codes follow in their default order. Empty =
	// built-in order. Frontend-only.
	NPCOverlayTagOrder []int `yaml:"npc_overlay_tag_order,omitempty" json:"npc_overlay_tag_order"`

	// NPCOverlayOutlineRules colour the NPC overlay's border (both surfaces)
	// when the target matches, first enabled match wins. Empty = no outline.
	// Frontend-only.
	NPCOverlayOutlineRules []NPCOutlineRule `yaml:"npc_overlay_outline_rules,omitempty" json:"npc_overlay_outline_rules"`

	// NPCOverlayOutlineRuleSets are per-character replacements for
	// NPCOverlayOutlineRules. A slice rather than a map so removing a
	// character's override survives the config PUT (which decodes over the
	// existing config and can't delete map keys). Frontend-only.
	NPCOverlayOutlineRuleSets []NPCOutlineRuleSet `yaml:"npc_overlay_outline_rule_sets,omitempty" json:"npc_overlay_outline_rule_sets"`

	// NPCOverlayConsiderBorderOff turns off the NPC overlay's /con border (red
	// for scowls, amber for threatening) and standing label. Stored as "off"
	// so the zero value, and every existing config, has it on. Frontend-only.
	NPCOverlayConsiderBorderOff bool `yaml:"npc_overlay_consider_border_off,omitempty" json:"npc_overlay_consider_border_off"`

	// RaidReadinessMode picks what the Raid Readiness overlay and dashboard
	// panel show: "" (default) = the raid composition summary (member count,
	// per-class counts, missing classes); "encounter" = the MIN-role gap check
	// for the encounter picked on the Raid Composition page. Frontend-only.
	RaidReadinessMode string `yaml:"raid_readiness_mode,omitempty" json:"raid_readiness_mode,omitempty"`

	// OverlayLockedModes maps each popout overlay (by its canonical name:
	// "dps", "buffTimer", "detrimTimer", "npc", "rollTracker",
	// "respawnTimer") to how it behaves while locked:
	//   "interactive"  — hover the overlay to scroll / clear individual rows;
	//                     move off and clicks pass through to the game (default)
	//   "clickthrough" — only the title-bar buttons are clickable; scrolling
	//                     and clicks everywhere else pass through to the game
	// Missing keys default to "interactive" (the pre-existing behaviour), so
	// the map can be nil/omitted for upgrading users with no migration.
	OverlayLockedModes map[string]string `yaml:"overlay_locked_modes,omitempty" json:"overlay_locked_modes,omitempty"`

	// OverlayFadeModes overrides OverlayFadeEnabled per popout overlay (same
	// canonical names as OverlayLockedModes): "on" or "off". A missing or
	// empty value follows the global toggle, so a nil map is the pre-existing behaviour.
	// Lets multi-monitor users fade overlays over the game window while
	// keeping ones on another screen solid.
	OverlayFadeModes map[string]string `yaml:"overlay_fade_modes,omitempty" json:"overlay_fade_modes,omitempty"`

	// OverlayOpacities overrides OverlayOpacity per popout overlay (same
	// canonical names), 0.0-1.0. A negative or missing value follows the global
	// setting. Negative rather than a deleted key because a config PUT decodes
	// over the existing map, so a removed key would survive server-side. Lets
	// multi-monitor users keep overlays over the game see-through while ones on
	// another screen stay solid.
	OverlayOpacities map[string]float64 `yaml:"overlay_opacities,omitempty" json:"overlay_opacities,omitempty"`

	// Roll Tracker overlay defaults, remembered across sessions. The tracker
	// is otherwise stateless across restarts, but these UI preferences (e.g.
	// a guild that always rolls lowest-wins, or runs in timer mode) should
	// stick. Empty/zero means "use the built-in default" (highest / manual /
	// DefaultAutoStopSeconds).
	RollTrackerWinnerRule      string `yaml:"roll_tracker_winner_rule,omitempty" json:"roll_tracker_winner_rule,omitempty"`
	RollTrackerMode            string `yaml:"roll_tracker_mode,omitempty" json:"roll_tracker_mode,omitempty"`
	RollTrackerAutoStopSeconds int    `yaml:"roll_tracker_auto_stop_seconds,omitempty" json:"roll_tracker_auto_stop_seconds,omitempty"`
	// RollTrackerProfile is the active grouping profile, stored as a JSON
	// blob (the structured RollProfile lives in the rolltracker package; the
	// config layer round-trips it opaquely). Empty means the simple default.
	RollTrackerProfile string `yaml:"roll_tracker_profile,omitempty" json:"roll_tracker_profile,omitempty"`
	// RollTrackerSavedProfiles are the user's named custom grouping profiles,
	// listed alongside the built-in presets so switching to Simple (or any
	// preset) and back doesn't lose a custom tier setup. Purely a library —
	// the active profile is still RollTrackerProfile.
	RollTrackerSavedProfiles []RollSavedProfile `yaml:"roll_tracker_saved_profiles,omitempty" json:"roll_tracker_saved_profiles,omitempty"`

	// SidebarHidden lists side-nav route keys (e.g. "/loot") the user has
	// hidden from the navigation menu. Hiding only removes the tab from the
	// sidebar — the page is still reachable by URL. Empty/omitted = nothing
	// hidden. The fixed controls (back/forward, search, character switcher,
	// settings) are never hideable.
	SidebarHidden []string `yaml:"sidebar_hidden,omitempty" json:"sidebar_hidden,omitempty"`

	// SidebarOrder is a flat list of side-nav route keys in the user's
	// preferred display order. Items are ordered within their section by their
	// position here; keys absent from the list keep their default order after
	// the listed ones. Empty/omitted = default order.
	SidebarOrder []string `yaml:"sidebar_order,omitempty" json:"sidebar_order,omitempty"`

	// SidebarFavorites lists side-nav route keys the user has starred as
	// favorites. Favorited items render in a pinned "Favorites" section at
	// the top of the sidebar, in addition to their normal section. A hidden
	// item is never shown, even if favorited. Empty/omitted = no favorites.
	SidebarFavorites []string `yaml:"sidebar_favorites,omitempty" json:"sidebar_favorites,omitempty"`

	// ToursSeen lists the ids of in-app guided tours the user has finished
	// or explicitly skipped. A tour auto-starts on the first visit to its
	// page until its id is here; replaying from Help ignores the list.
	ToursSeen []string `yaml:"tours_seen,omitempty" json:"tours_seen,omitempty"`

	// GettingStarted holds the Getting Started checklist's saved
	// milestones. Items backed by durable state (EQ folder, overlay layout,
	// installed packs) are derived live and not stored here.
	GettingStarted GettingStartedState `yaml:"getting_started,omitempty" json:"getting_started"`

	// ── Local TTS (Piper) ─────────────────────────────────────────────────
	// Opt-in, power-user local neural TTS. Piper is a user-installed external
	// program (like Zeal/EQW) — PQC bundles nothing. When enabled and pointed
	// at a valid piper executable + .onnx voice model, a trigger/alert voice of
	// "piper:local" is synthesized to a cached WAV by the Go backend and played
	// through the normal sound pipeline. Any failure falls back to Web Speech.
	// See docs/piper-tts-plan.md. All fields default to zero (disabled), so
	// upgrading users are unaffected and no migration is needed.
	PiperEnabled   bool   `yaml:"piper_enabled,omitempty" json:"piper_enabled"`
	PiperExePath   string `yaml:"piper_exe_path,omitempty" json:"piper_exe_path"`
	PiperModelPath string `yaml:"piper_model_path,omitempty" json:"piper_model_path"`
	// PiperMode selects synthesis strategy: "spawn" (default, a fresh
	// subprocess per phrase) or "warm" (Phase 2, one persistent subprocess
	// kept alive across requests so the voice model only loads once). Empty
	// is treated as "spawn".
	PiperMode string `yaml:"piper_mode,omitempty" json:"piper_mode"`

	// ── Local TTS (Kokoro) ────────────────────────────────────────────────
	// Second opt-in local neural TTS provider, alongside Piper (see
	// internal/kokorotts) — a self-hosted Kokoro-FastAPI server the user
	// runs themselves (e.g. `docker run`), reached over HTTP. Unlike Piper
	// there's no exe/model file to point at: KokoroBaseURL is the service's
	// address (e.g. "http://localhost:8880"), and the voice catalog is
	// fetched live from it. When enabled and reachable, a trigger/alert
	// voice of "kokoro:local" is synthesized to a cached WAV by the Go
	// backend and played through the normal sound pipeline. Any failure
	// falls back to Web Speech. All fields default to zero (disabled).
	KokoroEnabled bool   `yaml:"kokoro_enabled,omitempty" json:"kokoro_enabled"`
	KokoroBaseURL string `yaml:"kokoro_base_url,omitempty" json:"kokoro_base_url"`
	// KokoroVoice is the API voice id, e.g. "af_heart". Empty defaults to
	// "af_heart".
	KokoroVoice string `yaml:"kokoro_voice,omitempty" json:"kokoro_voice"`
	// KokoroSpeed is the CLI --speed multiplier. Empty/zero defaults to 1.0.
	KokoroSpeed float64 `yaml:"kokoro_speed,omitempty" json:"kokoro_speed"`

	// WishlistWatch configures the wishlist watcher: an alert fired when a
	// wishlisted item's name appears anywhere in the active character's log
	// (loot lines, chat, raid calls, ...). See internal/wishlistwatch. Off by
	// default — opt-in like the other alert-style preview features.
	WishlistWatch WishlistWatchSettings `yaml:"wishlist_watch,omitempty" json:"wishlist_watch"`

	// PoPHailReminder configures the zone-in PoP flag hail reminder: an alert
	// fired on entering a zone where the active character has a flag hail
	// available (e.g. Elder Poxbourne in Tranquility after Terris Thule). See
	// internal/popflag. Off by default.
	PoPHailReminder PoPHailReminderSettings `yaml:"pop_hail_reminder,omitempty" json:"pop_hail_reminder"`

	// ── Discord Voice overlay ─────────────────────────────────────────────
	// Embeds Discord's own hosted StreamKit Overlay page
	// (streamkit.discord.com/overlay/voice/{guild}/{channel}) in a popout
	// overlay window — see issue #150. We never talk to Discord's API
	// ourselves; the user generates each URL themselves via Discord's site
	// (which handles its own OAuth against Discord's pre-approved StreamKit
	// app, not ours) and pastes it in. Each link is pinned to one guild+
	// channel — there's no way to auto-follow the user's current channel
	// without the same gated rpc.voice.read scope Discord already declined
	// for us. So instead of a single URL, the user can save several named
	// links (one per voice channel they use) and pick which one is active —
	// switching channels is then a dropdown pick, not a re-paste. Off by
	// default.
	DiscordVoiceEnabled bool `yaml:"discord_voice_enabled,omitempty" json:"discord_voice_enabled"`
	// DiscordVoiceLinks is the user's saved StreamKit links. Managed entirely
	// client-side via updateConfig, like SidebarFavorites/DPSClassColors —
	// no dedicated backend CRUD, the Go side just stores and returns it.
	DiscordVoiceLinks []DiscordVoiceLink `yaml:"discord_voice_links,omitempty" json:"discord_voice_links"`
	// DiscordVoiceActiveLinkID selects which DiscordVoiceLinks entry (by ID)
	// is currently loaded into the overlay. Empty/no match = nothing loaded.
	DiscordVoiceActiveLinkID string `yaml:"discord_voice_active_link_id,omitempty" json:"discord_voice_active_link_id"`
	// DiscordVoiceMinimalMode: by default the header AND content area both
	// follow overlay_opacity/overlay_fade_enabled exactly like every other
	// overlay, for visual consistency. Setting this true is an opt-in "clean"
	// look for once the window is positioned where it's wanted: both the
	// header and the background tint fade to fully transparent permanently
	// (ignoring overlay_opacity), leaving only the live Discord avatars/names
	// visible — the header's lock/close controls stay put with no backdrop
	// behind them, just without the shaded box. Off by default.
	DiscordVoiceMinimalMode bool `yaml:"discord_voice_minimal_mode,omitempty" json:"discord_voice_minimal_mode"`

	// DiscordWebhooks is the user's saved Discord incoming webhooks — a name
	// they picked plus the URL Discord issued in a channel's Integrations →
	// Webhooks settings. Referenced BY ID from a trigger's discord_webhook
	// action (trigger.Action.WebhookID) rather than storing the URL directly
	// on the action: trigger categories/packs can be exported and shared
	// (see internal/trigger/packs.go), and that export has no field
	// stripping, so a URL living on the action would leak verbatim to
	// whoever imports the pack. Keeping the URL only here means export only
	// ever carries the opaque reference. Managed entirely client-side via
	// updateConfig, like DiscordVoiceLinks — no dedicated backend CRUD.
	DiscordWebhooks []DiscordWebhook `yaml:"discord_webhooks,omitempty" json:"discord_webhooks"`

	// ZealItemDisplaySeen records that the installed Zeal has sent at least
	// one item display pipe event (a proposed Zeal message, not in any
	// release yet). Set by the backend on the first event, never by the
	// user; it reveals the Item Info overlay, which stays hidden until then
	// so users on a Zeal without the message never see a dead feature.
	ZealItemDisplaySeen bool `yaml:"zeal_item_display_seen,omitempty" json:"zeal_item_display_seen"`

	// ZealChatLinksSeen records that Zeal's pipe chat has carried an item
	// link. Set by the backend, never the user. Chat window links open the
	// Item Info overlay, so it also reveals that overlay.
	ZealChatLinksSeen bool `yaml:"zeal_chat_links_seen,omitempty" json:"zeal_chat_links_seen"`

	// ZealCapsSeen records, per Zeal settings checklist entry (see
	// zeal/caps.go), the Zeal build it was last seen working on, so features
	// from Zeal test builds stay listed across restarts but drop off when
	// Zeal is updated, replaced or the EQ folder changes.
	ZealCapsSeen map[string]string `yaml:"zeal_caps_seen,omitempty" json:"zeal_caps_seen,omitempty"`

	// ItemInfoOverlay is the Item Info overlay's display setup: which
	// sections and fields show on each surface, their order, and how long a
	// list gets before it collapses to a count. Frontend-only; the backend
	// just seeds the defaults (see seedItemInfoOverlay).
	ItemInfoOverlay ItemInfoOverlaySettings `yaml:"item_info_overlay,omitempty" json:"item_info_overlay"`

	// PetOverlay configures the Pet overlay: the broken→finder swap delay,
	// the finder's row count, its three alerts, and the per-character buff
	// watch lists. Read by the backend pet tracker (swap delay, alerts) and
	// the panel (finder rows).
	PetOverlay PetOverlaySettings `yaml:"pet_overlay,omitempty" json:"pet_overlay"`
}

// PetOverlaySettings configures the Pet overlay. Zero values mean "use the
// default" (see the Default* constants below), matching this file's
// convention for omitempty numeric settings.
type PetOverlaySettings struct {
	// SwapDelaySecs is how long the broken-pet card stays up before the panel
	// returns to the charm finder.
	SwapDelaySecs int `yaml:"swap_delay_secs,omitempty" json:"swap_delay_secs"`
	// FinderRows is how many pets the compact finder lists.
	FinderRows int `yaml:"finder_rows,omitempty" json:"finder_rows"`

	// CharmExpiring fires once per charm when its timer reaches Threshold
	// seconds left. LowHP fires when the pet's HP drops to Threshold percent
	// (re-arming once it recovers 10 points above). BuffMissing fires when a
	// spell on the active character's watch list is neither timed on the pet
	// nor in a recent /pet health reply.
	CharmExpiring PetAlertSettings `yaml:"charm_expiring,omitempty" json:"charm_expiring"`
	LowHP         PetAlertSettings `yaml:"low_hp,omitempty" json:"low_hp"`
	BuffMissing   PetAlertSettings `yaml:"buff_missing,omitempty" json:"buff_missing"`

	// WatchLists maps a lowercase character name to the spells that
	// character keeps on its pets, separately for charmed and summoned pets.
	WatchLists map[string]PetWatchList `yaml:"watch_lists,omitempty" json:"watch_lists,omitempty"`
}

// PetAlertSettings is one Pet overlay alert. Template tokens: {pet} always;
// {spell} and {secs} for CharmExpiring; {hp} for LowHP; {spells} for
// BuffMissing. Threshold is seconds (CharmExpiring) or percent (LowHP) and is
// unused by BuffMissing. The action fields mirror WishlistWatchSettings.
type PetAlertSettings struct {
	Enabled   bool   `yaml:"enabled,omitempty" json:"enabled"`
	Threshold int    `yaml:"threshold,omitempty" json:"threshold"`
	Template  string `yaml:"template,omitempty" json:"template"`

	OverlayEnabled      bool    `yaml:"overlay_enabled,omitempty" json:"overlay_enabled"`
	OverlayColor        string  `yaml:"overlay_color,omitempty" json:"overlay_color"`
	OverlayDurationSecs float64 `yaml:"overlay_duration_secs,omitempty" json:"overlay_duration_secs"`

	TTSEnabled bool   `yaml:"tts_enabled,omitempty" json:"tts_enabled"`
	TTSVoice   string `yaml:"tts_voice,omitempty" json:"tts_voice"`
	TTSVolume  int    `yaml:"tts_volume,omitempty" json:"tts_volume"`

	SoundEnabled bool   `yaml:"sound_enabled,omitempty" json:"sound_enabled"`
	SoundPath    string `yaml:"sound_path,omitempty" json:"sound_path"`
	SoundVolume  int    `yaml:"sound_volume,omitempty" json:"sound_volume"`
}

// PetWatchList is one character's pet buff watch list.
type PetWatchList struct {
	Charm    []string `yaml:"charm,omitempty" json:"charm,omitempty"`
	Summoned []string `yaml:"summoned,omitempty" json:"summoned,omitempty"`
}

// Pet overlay defaults, applied where a PetOverlaySettings field is zero.
const (
	DefaultPetSwapDelaySecs         = 10
	DefaultPetFinderRows            = 8
	DefaultPetCharmExpiringSecs     = 30
	DefaultPetLowHPPct              = 30
	DefaultPetCharmExpiringTemplate = "Charm on {pet} breaks in {secs}s"
	DefaultPetLowHPTemplate         = "{pet} at {hp}% HP"
	DefaultPetBuffMissingTemplate   = "{pet} is missing {spells}"
)

// ItemInfoOverlaySettings configures the Item Info overlay's summary card.
// HiddenItems uses the NPC overlay's key scheme: "section.<id>" hides a whole
// section and "<section>.<field>" one row inside it; a "dashboard:" or
// "popout:" prefix limits the key to that surface.
type ItemInfoOverlaySettings struct {
	// SectionOrder is the saved section order; unknown ids are dropped and
	// missing ones keep their default slot at the end.
	SectionOrder []string `yaml:"section_order,omitempty" json:"section_order"`
	HiddenItems  []string `yaml:"hidden_items,omitempty" json:"hidden_items"`
	// ListLimit is how many vendors/quests/recipes a section lists before it
	// collapses to a count; SectionLimits overrides it per section id.
	ListLimit     int            `yaml:"list_limit,omitempty" json:"list_limit"`
	SectionLimits map[string]int `yaml:"section_limits,omitempty" json:"section_limits"`
	// EmptyModes maps a section id to "show" (an explicit "no" line) or
	// "hide" when it has nothing; "" or missing means the section's default.
	EmptyModes map[string]string `yaml:"empty_modes,omitempty" json:"empty_modes"`
	// AutoShow opens the popout when an item link is clicked in game;
	// AutoHideSecs (0 = never) clears the item after that long untouched,
	// folding the popout to its title bar.
	AutoShow     bool `yaml:"auto_show,omitempty" json:"auto_show"`
	AutoHideSecs int  `yaml:"auto_hide_secs,omitempty" json:"auto_hide_secs"`
	// DefaultsSeeded marks that the default hidden sections were applied
	// once, so a user who later shows everything doesn't get them back.
	DefaultsSeeded bool `yaml:"defaults_seeded,omitempty" json:"defaults_seeded"`
}

// DefaultItemInfoListLimit is the list length before a section collapses.
const DefaultItemInfoListLimit = 5

// seedItemInfoOverlay applies the Item Info overlay defaults: Drops From and
// Other Sources start hidden (the feature request had them unticked), as does
// the long Races row, and a missing list limit becomes the default. Returns
// true when anything changed.
func seedItemInfoOverlay(p *Preferences) bool {
	s := &p.ItemInfoOverlay
	changed := false
	if !s.DefaultsSeeded {
		if len(s.HiddenItems) == 0 {
			s.HiddenItems = []string{"section.drops", "section.sources", "facts.races"}
		}
		s.DefaultsSeeded = true
		changed = true
	}
	if s.ListLimit <= 0 {
		s.ListLimit = DefaultItemInfoListLimit
		changed = true
	}
	return changed
}

// DiscordVoiceLink is one saved StreamKit voice-overlay link — a name the
// user picked (e.g. "Raid channel", "Guild Hangout") plus the URL Discord's
// StreamKit tool generated for that one guild+channel. See Preferences.
// DiscordVoiceLinks/DiscordVoiceActiveLinkID and issue #150.
type DiscordVoiceLink struct {
	ID   string `yaml:"id" json:"id"`
	Name string `yaml:"name" json:"name"`
	URL  string `yaml:"url" json:"url"`
}

// DiscordWebhook is one saved Discord incoming webhook — see
// Preferences.DiscordWebhooks.
type DiscordWebhook struct {
	ID   string `yaml:"id" json:"id"`
	Name string `yaml:"name" json:"name"`
	URL  string `yaml:"url" json:"url"`
}

// WishlistWatchSettings configures the wishlist watcher's matching scope and
// alert actions. Mirrors the fields of trigger.Action (overlay text / TTS /
// sound) rather than importing that type, matching the existing convention
// (see OverlayPosition) of keeping config decoupled from the trigger package.
type WishlistWatchSettings struct {
	// Enabled turns the watcher on.
	Enabled bool `yaml:"enabled,omitempty" json:"enabled"`

	// IncludeOtherChars extends alerts to every character's wishlist, not
	// just the active one — including no-drop items. The intended use is
	// swapping in an alt to loot for another character (e.g. one camped
	// outside a raid). Off by default: most users only want reminders about
	// their own active character's wishlist.
	IncludeOtherChars bool `yaml:"include_other_chars,omitempty" json:"include_other_chars"`

	// Template is the alert text. {item} and {character} tokens expand to the
	// matched item's name and the wishlisting character at fire time. Empty
	// falls back to DefaultWishlistWatchTemplate.
	Template string `yaml:"template,omitempty" json:"template"`

	// CooldownSecs suppresses a repeat alert for the SAME item within this
	// window, so a spammed auction line or an echoed loot message doesn't
	// fire repeatedly. 0 means "use the default" (DefaultWishlistWatchCooldownSecs) —
	// the YAML decoder can't tell a missing field from an explicit 0, so a
	// deliberate "no cooldown" isn't representable here, matching the
	// existing convention for this class of setting (e.g. ChatRetentionDays).
	CooldownSecs int `yaml:"cooldown_secs,omitempty" json:"cooldown_secs"`

	// Overlay text alert fields, mirroring trigger.Action's overlay_text case.
	OverlayEnabled      bool    `yaml:"overlay_enabled,omitempty" json:"overlay_enabled"`
	OverlayColor        string  `yaml:"overlay_color,omitempty" json:"overlay_color"`
	OverlayDurationSecs float64 `yaml:"overlay_duration_secs,omitempty" json:"overlay_duration_secs"`

	// Text-to-speech alert fields. Volume is 0-100, matching TimerAlertPref.
	TTSEnabled bool   `yaml:"tts_enabled,omitempty" json:"tts_enabled"`
	TTSVoice   string `yaml:"tts_voice,omitempty" json:"tts_voice"`
	TTSVolume  int    `yaml:"tts_volume,omitempty" json:"tts_volume"`

	// Sound alert fields. Volume is 0-100, matching TimerAlertPref.
	SoundEnabled bool   `yaml:"sound_enabled,omitempty" json:"sound_enabled"`
	SoundPath    string `yaml:"sound_path,omitempty" json:"sound_path"`
	SoundVolume  int    `yaml:"sound_volume,omitempty" json:"sound_volume"`
}

// PoPHailReminderSettings configures the zone-in PoP flag hail reminder's
// text and alert actions. Same overlay/TTS/sound field set as
// WishlistWatchSettings.
type PoPHailReminderSettings struct {
	// Enabled turns the reminder on.
	Enabled bool `yaml:"enabled,omitempty" json:"enabled"`

	// Template is the alert text. {hails}, {zone} and {character} expand to
	// the NPC names to hail, the zone entered, and the active character.
	// Empty falls back to DefaultPoPHailReminderTemplate.
	Template string `yaml:"template,omitempty" json:"template"`

	// CooldownSecs suppresses a repeat reminder for the same character and
	// zone within this window, so bouncing through a zone line doesn't
	// re-alert. 0 means "use the default" (DefaultPoPHailReminderCooldownSecs).
	CooldownSecs int `yaml:"cooldown_secs,omitempty" json:"cooldown_secs"`

	OverlayEnabled      bool    `yaml:"overlay_enabled,omitempty" json:"overlay_enabled"`
	OverlayColor        string  `yaml:"overlay_color,omitempty" json:"overlay_color"`
	OverlayDurationSecs float64 `yaml:"overlay_duration_secs,omitempty" json:"overlay_duration_secs"`

	TTSEnabled bool   `yaml:"tts_enabled,omitempty" json:"tts_enabled"`
	TTSVoice   string `yaml:"tts_voice,omitempty" json:"tts_voice"`
	TTSVolume  int    `yaml:"tts_volume,omitempty" json:"tts_volume"`

	SoundEnabled bool   `yaml:"sound_enabled,omitempty" json:"sound_enabled"`
	SoundPath    string `yaml:"sound_path,omitempty" json:"sound_path"`
	SoundVolume  int    `yaml:"sound_volume,omitempty" json:"sound_volume"`
}

// DefaultPoPHailReminderTemplate is the reminder text used when the user
// hasn't customized PoPHailReminderSettings.Template.
const DefaultPoPHailReminderTemplate = "Flag hail available: {hails}"

// DefaultPoPHailReminderCooldownSecs is the per-character, per-zone repeat
// suppression window used when PoPHailReminderSettings.CooldownSecs is unset.
const DefaultPoPHailReminderCooldownSecs = 60

// DefaultWishlistWatchTemplate is the alert text used when the user hasn't
// customized WishlistWatchSettings.Template.
const DefaultWishlistWatchTemplate = "{item} is on {character}'s wishlist"

// DefaultWishlistWatchCooldownSecs is the per-item repeat-alert suppression
// window used when WishlistWatchSettings.CooldownSecs is unset.
const DefaultWishlistWatchCooldownSecs = 30

// TimerAlertPref is a global default "fading soon" notification for the Custom
// Timer and Respawn overlays — the settings-page counterpart to a trigger's
// per-trigger TimerAlert. The frontend stores and fires it (mirroring
// useTimerAlerts), so the config package only persists the fields and never
// introspects them. Type is "play_sound" or "text_to_speech"; Seconds is the
// remaining-time threshold the alert fires at; volumes are 0–100.
type TimerAlertPref struct {
	Enabled     bool   `yaml:"enabled,omitempty" json:"enabled"`
	Seconds     int    `yaml:"seconds,omitempty" json:"seconds"`
	Type        string `yaml:"type,omitempty" json:"type"`
	SoundPath   string `yaml:"sound_path,omitempty" json:"sound_path"`
	Volume      int    `yaml:"volume,omitempty" json:"volume"`
	TTSTemplate string `yaml:"tts_template,omitempty" json:"tts_template"`
	Voice       string `yaml:"voice,omitempty" json:"voice"`
	TTSVolume   int    `yaml:"tts_volume,omitempty" json:"tts_volume"`

	// Overlay-text fields, used only when Type == "overlay_text". Mirror
	// trigger.TimerAlert's overlay-text fields exactly (same shared editor
	// renders both) — see that type's doc comment. Text supports the same
	// {npc}/{spell} placeholder as TTSTemplate; substitution happens entirely
	// client-side, same as every other field on this struct.
	Text         string           `yaml:"text,omitempty" json:"text,omitempty"`
	DurationSecs float64          `yaml:"duration_secs,omitempty" json:"duration_secs,omitempty"`
	Color        string           `yaml:"color,omitempty" json:"color,omitempty"`
	Position     *OverlayPosition `yaml:"position,omitempty" json:"position,omitempty"`
	FontSize     int              `yaml:"font_size,omitempty" json:"font_size,omitempty"`
	GlowColor    string           `yaml:"glow_color,omitempty" json:"glow_color,omitempty"`
	FontFamily   string           `yaml:"font_family,omitempty" json:"font_family,omitempty"`
	Align        string           `yaml:"align,omitempty" json:"align,omitempty"`
}

// Respawn-alert TTS default. The frontend mirrors these in
// frontend/src/lib/timerAlerts.ts — keep them in sync. The legacy spelling
// "respawned" is mispronounced by the speech engine ("R-E-S-P-awned"), so the
// hyphenated form is the current default; applyDefaults upgrades a saved pref
// still pinned to the exact legacy string (see the migration there).
const (
	legacyRespawnTTSTemplate  = "{npc} has respawned"
	DefaultRespawnTTSTemplate = "{npc} has re-spawned"
)

// OverlayPosition is an on-screen point in the trigger overlay window's
// local pixel space (mirrors trigger.ActionPosition, but lives here so the
// config package doesn't import the trigger package).
type OverlayPosition struct {
	X int `yaml:"x" json:"x"`
	Y int `yaml:"y" json:"y"`
}

// NPCOutlineRule outlines the NPC overlay when the target matches. Tag and
// class conditions are each optional (empty = ignored) but at least one must
// be set; when both are set, both must pass. JSON tags deliberately skip
// omitempty: the config PUT decodes slices over their old elements, so every
// field must be sent to avoid inheriting a stale value.
type NPCOutlineRule struct {
	ID      string `yaml:"id" json:"id"`
	Name    string `yaml:"name" json:"name"`
	Enabled bool   `yaml:"enabled" json:"enabled"`
	// Match is how Tags apply: "any", "all", or "none" (target has none).
	Match string `yaml:"match" json:"match"`
	// Tags are special-ability codes.
	Tags []int `yaml:"tags" json:"tags"`
	// Classes are NPC class ids; the target's class must be one of them.
	Classes []int  `yaml:"classes" json:"classes"`
	Color   string `yaml:"color" json:"color"`
	Flash   bool   `yaml:"flash" json:"flash"`
}

// NPCOutlineRuleSet is one character's own outline rule list.
type NPCOutlineRuleSet struct {
	// Character is the lowercased character name.
	Character string           `yaml:"character" json:"character"`
	Rules     []NPCOutlineRule `yaml:"rules" json:"rules"`
}

// NPCOverlayTagStyle holds user overrides for NPC overlay special-ability
// badges. Colour maps store "" for "use the default" because the config PUT
// decodes over the existing config and can't delete map keys.
type NPCOverlayTagStyle struct {
	// CategoryColors maps a badge category ("attack", "damage_immune",
	// "cc_immune", "other") to a hex colour.
	CategoryColors map[string]string `yaml:"category_colors,omitempty" json:"category_colors,omitempty"`
	// TagColors maps a special-ability code (as a string) to a hex colour,
	// overriding its category colour.
	TagColors map[string]string `yaml:"tag_colors,omitempty" json:"tag_colors,omitempty"`
	// Emphasized lists ability codes drawn with a glow so they stand out.
	Emphasized []int `yaml:"emphasized,omitempty" json:"emphasized,omitempty"`
}

// NPCOverlaySections toggles individual NPC overlay sections on/off. All
// fields default to true so behaviour is unchanged for upgrading users.
type NPCOverlaySections struct {
	Identity         bool `yaml:"identity" json:"identity"`
	Combat           bool `yaml:"combat" json:"combat"`
	Resists          bool `yaml:"resists" json:"resists"`
	Attributes       bool `yaml:"attributes" json:"attributes"`
	SpecialAbilities bool `yaml:"special_abilities" json:"special_abilities"`
	Faction          bool `yaml:"faction" json:"faction"`
	// Behavior is the aggro radius / assist radius / attack delay section.
	Behavior bool `yaml:"behavior" json:"behavior"`
	// Spells is the master toggle for the caster-summary section (highlights are
	// always shown when it's on). SpellsProcs / SpellsSignature / SpellsClass are
	// the per-group sub-toggles for procs, named signature spells, and the
	// inherited class-list counts respectively.
	Spells          bool `yaml:"spells" json:"spells"`
	SpellsProcs     bool `yaml:"spells_procs" json:"spells_procs"`
	SpellsSignature bool `yaml:"spells_signature" json:"spells_signature"`
	SpellsClass     bool `yaml:"spells_class" json:"spells_class"`
	// Distance is the player→target distance readout and the caster spells'
	// in-reach markers. Needs a Zeal build that reports target descriptors.
	Distance bool `yaml:"distance" json:"distance"`
}

// CHChainSettings configures the Complete-Heal-chain overlay matcher, which
// watches raid chat for chain-call lines and creates ch_chain countdown timers.
type CHChainSettings struct {
	// Enabled turns the matcher on. When false, no ch_chain timers are
	// created and the CH Chain overlay stays empty. On by default for fresh
	// installs.
	Enabled bool `yaml:"enabled" json:"enabled"`

	// Pattern is the regex matched against each raw raid-chat line. It must
	// capture named groups `caster`, `chainnum`, and `target`. Empty means
	// "use the built-in default" (DefaultCHChainPattern).
	Pattern string `yaml:"pattern" json:"pattern"`

	// SecondaryEnabled turns on a second, independent chain (a ramp/split
	// chain healed alongside the main tank chain). Calls matching
	// SecondaryPattern get their own ch_chain_2 timers, which the overlay
	// and metronome can switch to. When enabled, the settings UI swaps the
	// default primary pattern to its numeric-only variant and fills the
	// secondary with the letters-only variant so AAA/BBB ramp calls split
	// away from 001/002 main-chain calls out of the box.
	SecondaryEnabled bool `yaml:"secondary_enabled" json:"secondary_enabled"`

	// SecondaryPattern is the regex for the secondary chain, with the same
	// named-group contract as Pattern. Empty means "use the built-in
	// letters-only default" (DefaultCHChainSecondaryPattern). Only consulted
	// when SecondaryEnabled is true; it is tried BEFORE Pattern so letter
	// calls still route to the secondary chain even if the primary pattern
	// also happens to match them.
	SecondaryPattern string `yaml:"secondary_pattern" json:"secondary_pattern"`

	// IntervalSecs is the EXPECTED chain cadence — the spacing the raid is
	// aiming for between consecutive casts. The overlay no longer uses it to
	// size the countdown bars (those now run the fixed CH cast time); it's a
	// reference baseline the overlay compares the live measured cadence
	// against to flag a stalled chain. Fractional values (e.g. 4.5) are
	// allowed. 0 means "use DefaultCHChainIntervalSecs".
	IntervalSecs float64 `yaml:"interval_secs" json:"interval_secs"`

	// PossibleMissEnabled turns on cast-begin correlation: each chain
	// callout's captured caster is watched for a "begins to cast a spell"
	// line (the generic bystander message EQ shows to anyone nearby when a
	// player starts casting ANY multi-tick spell, or "You begin casting …"
	// for the caster's own log) within the callout's 10s cast window (see
	// internal/chchain's CastWatcher). If it never appears, the timer is
	// flagged a possible miss so the CH Chain overlay can show it in red.
	// Purely additive — never alters chain-call matching or timer creation,
	// so it can be turned off independently of the chain tracking itself if
	// it proves noisy.
	//
	// Deliberately NOT keyed off the heal actually landing (an earlier
	// design): that bystander text is range-limited to the TARGET's
	// position, which raid positioning often puts far from the clerics
	// themselves, and it also fired near the 10s expiry boundary, racing
	// pruneExpired. Cast-begin correlation is range-limited to the CASTER's
	// position instead — reliable, since CH-chain casters cluster together —
	// and confirms within ~0-2s of the callout instead of at the boundary.
	// It also works identically for every class (Cleric Complete Healing,
	// Druid Tunare's/Karana's Renewal, …) since it never inspects which
	// spell was cast, only that the announced caster began casting
	// something near the right time — no more per-spell regex to keep in
	// sync with which heal a class's chain macro actually casts.
	PossibleMissEnabled bool `yaml:"possible_miss_enabled" json:"possible_miss_enabled"`

	// PossibleMissMigrated is a one-time migration marker (see applyDefaults)
	// — not surfaced in the UI.
	PossibleMissMigrated bool `yaml:"possible_miss_migrated" json:"-"`

	// InterruptDetectionEnabled turns on a refinement of PossibleMissEnabled:
	// a chain timer already confirmed by a "begins to cast" line is
	// un-confirmed and re-flagged a possible miss if that same caster is then
	// observed being interrupted ("<Name>'s casting is interrupted!" for a
	// bystander, "Your spell is interrupted." for the local player) before
	// the cast would have landed. Without this, an interrupted cast quietly
	// expires looking identical to a landed one, since confirmation only
	// ever checked that a cast STARTED, not that it finished.
	//
	// Off by default, independently of PossibleMissEnabled: this only takes
	// effect when PossibleMissEnabled is also true, and only adds a second,
	// narrower way to flag a possible miss — it never changes existing
	// confirm/expiry behavior for anyone who leaves it off, so guilds already
	// happy with the current chain overlay are entirely unaffected.
	InterruptDetectionEnabled bool `yaml:"interrupt_detection_enabled" json:"interrupt_detection_enabled"`
}

// CHCastSecs is Complete Heal's cast time in seconds. Each ch_chain countdown
// bar runs this long so it reads as "time until this cleric's heal lands",
// making chain gaps visible. A constant of the spell, not user-configurable.
const CHCastSecs = 10

// DefaultCHChainPattern matches the common guild chain-call formats, e.g.
// "Soandso tells the raid, '--- 001 --- CH Winian with << 100% Mana >>'",
// capturing caster, chainnum, and target. It tolerates a range of channels
// (raid/group/guild tells, party/raid/guild "tell your", custom channel
// tells, OOC, shout, auction) and decorations around the number and target.
//
// Note: this is RE2 (Go's regexp), which has no backreferences. The user
// feedback pattern expressed the letter-marker form as a same-letter
// backreference ((?<letter>[A-Za-z])\k<letter>{2,3}); RE2 can't enforce
// "same letter repeated", so chainnum's letter branch is [A-Za-z]{3,4} (the
// surrounding CH/COMPLETE HEALING context keeps it from over-matching).
// Numeric markers parse to their position directly; letter markers map
// A=1, B=2, … from the first letter in the matcher.
//
// The pattern is assembled from a shared prefix/suffix around the chainnum
// branch so the single-chain default (numbers OR letters) and the split
// numeric-only / letters-only variants used by the secondary-chain feature
// stay in lockstep. Mirrored in frontend/src/lib/chChainPatterns.ts — keep
// them in sync.
const (
	// Channel verbs carry an optional trailing "s" (tells?, says?, shouts?,
	// auctions?) so both conjugations match: third person for others' casts
	// ("Soandso shouts") AND second person for your own ("You shout"). Missing
	// the "?" on shout/OOC was a bug — own shout/OOC chain calls never matched.
	chChainPatternPrefix = `^(?P<caster>(You|[A-Z][a-z]{3,14})) (?:tells? (?:the (?:raid|group|guild)|your (party|raid|guild)|[A-Za-z]+(?:-[A-Za-z]+)+:\d)|says? out of character|shouts?|auctions?),\s+'[^a-zA-Z0-9]*\b(?P<chainnum>`
	// The heal token tolerates the common calling variants: "CH",
	// "COMPLETE HEALING", "DCH" (druid complete heal), and a bare "RAMP"
	// marker. Each is whole-word-anchored (\b…\b) so the surrounding context
	// keeps it from over-matching ordinary chat.
	chChainPatternSuffix = `)[^a-zA-Z0-9]*\b(?:DCH|CH|COMPLETE HEALING|RAMP)\b(?:[^a-zA-Z0-9]*(?:on|to)[^a-zA-Z0-9]*)?[^a-zA-Z0-9]*(?P<target>[A-Z][a-z]{3,14})\b(.*)$`

	// DefaultCHChainPattern is the single-chain catch-all: numeric (001) and
	// letter (AAA) markers both feed the one main chain.
	DefaultCHChainPattern = chChainPatternPrefix + `\d{3,4}|[A-Za-z]{3,4}` + chChainPatternSuffix

	// DefaultCHChainNumericPattern matches only numeric markers (001 002 …).
	// The settings UI swaps the primary pattern to this when the secondary
	// chain is enabled, so letter calls stop feeding the main chain.
	DefaultCHChainNumericPattern = chChainPatternPrefix + `\d{3,4}` + chChainPatternSuffix

	// DefaultCHChainSecondaryPattern matches only letter markers (AAA BBB …),
	// the common ramp/split-chain calling style.
	DefaultCHChainSecondaryPattern = chChainPatternPrefix + `[A-Za-z]{3,4}` + chChainPatternSuffix
)

// legacyCHChainPrefixV2 is the chChainPatternPrefix value shipped before the
// shout/OOC verbs gained their optional trailing "s" (own casts not matched).
// Kept verbatim so the three v2 defaults below can be reconstructed for the
// upgrade map.
const legacyCHChainPrefixV2 = `^(?P<caster>(You|[A-Z][a-z]{3,14})) (?:tells? (?:the (?:raid|group|guild)|your (party|raid|guild)|[A-Za-z]+(?:-[A-Za-z]+)+:\d)|says out of character|shouts|auctions?),\s+'[^a-zA-Z0-9]*\b(?P<chainnum>`

// legacyCHChainSuffixV3 is the chChainPatternSuffix value shipped before the
// heal token expanded from "CH"/"COMPLETE HEALING" to also accept "DCH" and
// "RAMP". Kept verbatim so the prior defaults (which paired this suffix with
// either prefix) can be reconstructed for the upgrade maps.
const legacyCHChainSuffixV3 = `)[^a-zA-Z0-9]*\b(?:CH|COMPLETE HEALING)\b(?:[^a-zA-Z0-9]*(?:on|to)[^a-zA-Z0-9]*)?[^a-zA-Z0-9]*(?P<target>[A-Z][a-z]{3,14})\b(.*)$`

// legacyCHChainPatternUpgrades maps every PREVIOUS shipped value of the
// primary pattern (catch-all or numeric-only when split) to its current
// equivalent. applyDefaults upgrades a saved pattern that exactly matches a
// key — configs snapshot the default at save time, so without this an
// upgrading user would stay pinned to an old default forever (and the settings
// UI's default-detection, e.g. the secondary-chain pattern swap, wouldn't
// recognize their pattern as a default). Hand-customized patterns never match
// and are left alone. Add the outgoing values whenever a default changes.
var legacyCHChainPatternUpgrades = map[string]string{
	// v1 (89f3cd1): numeric-only, raid tells only, strict dash decorations.
	`^(?P<caster>\w+) tells the raid, '-+\s*0*(?P<chainnum>\d+)\s*-+\s*CH\s+(?P<target>\w+)`: DefaultCHChainPattern,
	// v2: own "shout"/"say OOC" not matched (verbs lacked the optional "s").
	legacyCHChainPrefixV2 + `\d{3,4}|[A-Za-z]{3,4}` + legacyCHChainSuffixV3: DefaultCHChainPattern,
	legacyCHChainPrefixV2 + `\d{3,4}` + legacyCHChainSuffixV3:               DefaultCHChainNumericPattern,
	// v3: current prefix, heal token CH/COMPLETE HEALING only (pre DCH/RAMP).
	chChainPatternPrefix + `\d{3,4}|[A-Za-z]{3,4}` + legacyCHChainSuffixV3: DefaultCHChainPattern,
	chChainPatternPrefix + `\d{3,4}` + legacyCHChainSuffixV3:               DefaultCHChainNumericPattern,
}

// legacyCHChainSecondaryUpgrades is the same upgrade map for the secondary
// (ramp/split) letters-only pattern.
var legacyCHChainSecondaryUpgrades = map[string]string{
	legacyCHChainPrefixV2 + `[A-Za-z]{3,4}` + legacyCHChainSuffixV3: DefaultCHChainSecondaryPattern,
	chChainPatternPrefix + `[A-Za-z]{3,4}` + legacyCHChainSuffixV3:  DefaultCHChainSecondaryPattern,
}

// DefaultCHChainIntervalSecs is the default per-cast countdown cadence.
const DefaultCHChainIntervalSecs = 6

// DefaultCHChainSettings returns the on-by-default settings for fresh installs.
func DefaultCHChainSettings() CHChainSettings {
	return CHChainSettings{
		Enabled:              true,
		Pattern:              DefaultCHChainPattern,
		SecondaryPattern:     DefaultCHChainSecondaryPattern,
		IntervalSecs:         DefaultCHChainIntervalSecs,
		PossibleMissEnabled:  true,
		PossibleMissMigrated: true,
	}
}

// DefaultNPCOverlaySections returns the all-visible default — matches the
// behaviour before this preference existed (Faction was added later and is
// also on by default; see the migration in applyDefaults for existing configs).
// npcSectionFlags pairs each NPCOverlaySections field with its section key id
// (the field's JSON name), for migrateNPCSectionsToHidden.
func npcSectionFlags(s *NPCOverlaySections) []struct {
	id string
	on bool
} {
	return []struct {
		id string
		on bool
	}{
		{"identity", s.Identity}, {"combat", s.Combat}, {"resists", s.Resists},
		{"attributes", s.Attributes}, {"special_abilities", s.SpecialAbilities},
		{"faction", s.Faction}, {"behavior", s.Behavior}, {"spells", s.Spells},
		{"spells_procs", s.SpellsProcs}, {"spells_signature", s.SpellsSignature},
		{"spells_class", s.SpellsClass}, {"distance", s.Distance},
	}
}

// migrateNPCSectionsToHidden moves sections switched off in the per-surface
// structs into the hidden-items lists, then turns every struct flag on. The
// keys go into the global list and every per-character list, since a
// character's list replaces the global one rather than adding to it.
func migrateNPCSectionsToHidden(p *Preferences) {
	dash := npcSectionFlags(&p.NPCOverlayDashboardSections)
	pop := npcSectionFlags(&p.NPCOverlayPopoutSections)
	var keys []string
	for i := range dash {
		key := "section." + dash[i].id
		switch {
		case !dash[i].on && !pop[i].on:
			keys = append(keys, key)
		case !dash[i].on:
			keys = append(keys, "dashboard:"+key)
		case !pop[i].on:
			keys = append(keys, "popout:"+key)
		}
	}
	p.NPCOverlayDashboardSections = DefaultNPCOverlaySections()
	p.NPCOverlayPopoutSections = DefaultNPCOverlaySections()
	if len(keys) == 0 {
		return
	}
	p.NPCOverlayHiddenItems = append(p.NPCOverlayHiddenItems, keys...)
	for name, list := range p.NPCOverlayHiddenItemsByCharacter {
		p.NPCOverlayHiddenItemsByCharacter[name] = append(append([]string(nil), list...), keys...)
	}
}

func DefaultNPCOverlaySections() NPCOverlaySections {
	return NPCOverlaySections{
		Identity:         true,
		Combat:           true,
		Resists:          true,
		Attributes:       true,
		SpecialAbilities: true,
		Faction:          true,
		Behavior:         true,
		Spells:           true,
		SpellsProcs:      true,
		SpellsSignature:  true,
		SpellsClass:      true,
		Distance:         true,
	}
}

// defaults returns a Config populated with sensible default values.
func defaults() Config {
	return Config{
		// 17654 is in the IANA registered range (1024-49151) but not used by
		// any well-known service — picked specifically to avoid collisions
		// with the more commonly squatted ports (8080, 3000, 5000, etc.).
		// If this port is still occupied on a particular user's machine the
		// server falls back to an OS-assigned port at startup.
		ServerAddr:     ":17654",
		CharacterClass: -1,
		Preferences: Preferences{
			OverlayOpacity: 0.25,
			// Detailed carries the most information and is the better default
			// in the large majority of zones; outline omits anything that is
			// not a wall, which loses features like Oasis of Marr's lake.
			MapStyle:                    MapStyleDetailed,
			MapShowGroup:                true,
			OverlayFadeDelaySecs:        2.5,
			MinimizeToTray:              true,
			ParseCombatLog:              true,
			OverlayDPSEnabled:           true,
			OverlayHPSEnabled:           false,
			OverlayEntityLinksEnabled:   true,
			RaidThreatEnabled:           false,
			MasterVolume:                100,
			TTSRate:                     1.0,
			ZoomFactor:                  1.0,
			NPCOverlayDashboardSections: DefaultNPCOverlaySections(),
			NPCOverlayPopoutSections:    DefaultNPCOverlaySections(),
			NPCOverlayCastRange:         200,
			WishlistWatch: WishlistWatchSettings{
				Template:     DefaultWishlistWatchTemplate,
				CooldownSecs: DefaultWishlistWatchCooldownSecs,
			},
			PoPHailReminder: PoPHailReminderSettings{
				Template:     DefaultPoPHailReminderTemplate,
				CooldownSecs: DefaultPoPHailReminderCooldownSecs,
			},
		},
		Backup: BackupSettings{
			AutoBackup: false,
			Schedule:   "off",
			MaxBackups: 10,
		},
		SpellTimer: SpellTimerSettings{
			TrackingScope: TrackingScopeCastByMe,
			// CastByMeMigrationDone is intentionally left false here so that
			// applyDefaults can detect a config file that predates the
			// migration. For brand-new files we set it to true in the
			// not-exist branch of LoadFrom.
		},
		Combat: CombatSettings{
			RetentionDays:       30,
			FightTimeoutSeconds: DefaultFightTimeoutSeconds,
		},
		CHChain:           DefaultCHChainSettings(),
		ChatRetentionDays: 30,
		RaidReplay:        RaidReplaySettings{RetentionDays: 30},
		LogTrim: LogTrimSettings{
			Mode:     LogTrimModeDays,
			KeepDays: DefaultLogTrimKeepDays,
			KeepMB:   DefaultLogTrimKeepMB,
			WarnMB:   DefaultLogWarnMB,
		},
		DPSClassColors: DefaultDPSClassColors(),
	}
}

// Manager holds a loaded Config and serializes concurrent access.
type Manager struct {
	mu   sync.RWMutex
	cfg  Config
	path string
}

// Load reads (or creates) the config file at the default location
// (~/.pq-companion/config.yaml) and returns a Manager.
func Load() (*Manager, error) {
	path, err := defaultPath()
	if err != nil {
		return nil, err
	}
	return LoadFrom(path)
}

// LoadFrom reads (or creates) the config file at the given path.
func LoadFrom(path string) (*Manager, error) {
	cfg := defaults()

	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		// File does not exist — write defaults so the user has a template.
		// New files are born already-migrated; the markers only matter for
		// pre-existing configs (the "anyone" spell-timer default, and the
		// raid-threat-on default that predates the Developer-tab gate).
		cfg.SpellTimer.CastByMeMigrationDone = true
		cfg.Preferences.RaidThreatMigratedOff = true
		seedItemInfoOverlay(&cfg.Preferences)
		m := &Manager{cfg: cfg, path: path}
		if saveErr := m.save(); saveErr != nil {
			// Non-fatal: we can operate without a file on disk.
			_ = saveErr
		}
		return m, nil
	}

	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	migrated := applyDefaults(&cfg)

	m := &Manager{cfg: cfg, path: path}
	if migrated {
		// Persist the migration so it doesn't run again next launch.
		_ = m.save()
	}
	return m, nil
}

// applyDefaults fills in fields the user's on-disk file may be missing.
// Older config files predate newly-added settings; setting safe defaults
// here keeps the engine and UI from having to special-case empty values.
//
// Returns true when a value was changed and the file should be re-saved.
func applyDefaults(cfg *Config) bool {
	changed := false
	// Hand-edited YAML may hold untrimmed or empty pronunciation rows.
	if norm := normalizeTTSPronunciations(cfg.Preferences.TTSPronunciations); !pronunciationsEqual(norm, cfg.Preferences.TTSPronunciations) {
		cfg.Preferences.TTSPronunciations = norm
		changed = true
	}
	// One-time migration: the prior default was "anyone", which produced
	// noisy overlays when other players were buffing each other. New default
	// is "cast_by_me". Existing configs that haven't been migrated yet are
	// rewritten exactly once; subsequent explicit choices of "anyone" are
	// preserved.
	if !cfg.SpellTimer.CastByMeMigrationDone {
		if cfg.SpellTimer.TrackingScope == "" || cfg.SpellTimer.TrackingScope == TrackingScopeAnyone {
			cfg.SpellTimer.TrackingScope = TrackingScopeCastByMe
		}
		cfg.SpellTimer.CastByMeMigrationDone = true
		changed = true
	}

	// One-time migration: raid-estimate threat mode used to default on. It is
	// now an experimental, Developer-tab-gated feature that is off by default,
	// because its per-player estimates mislead in many raid setups. Force it
	// off once for existing configs (which persisted the old on-by-default via
	// the previously-omitempty-less field); a later re-enable in the Developer
	// tab sticks because the marker keeps this from running again.
	if !cfg.Preferences.RaidThreatMigratedOff {
		cfg.Preferences.RaidThreatEnabled = false
		cfg.Preferences.RaidThreatMigratedOff = true
		changed = true
	} else if cfg.SpellTimer.TrackingScope == "" {
		cfg.SpellTimer.TrackingScope = TrackingScopeCastByMe
		changed = true
	}
	// Combat history retention default — applies to configs that predate
	// the combat history feature. The YAML decoder leaves missing numeric
	// fields at zero, so a missing value and an explicit "0" are
	// indistinguishable. Treat both as "use the default"; users who really
	// want pruning disabled can write a negative value (e.g. -1), which
	// pruneCombatHistory honours as "skip".
	if cfg.Combat.RetentionDays == 0 {
		cfg.Combat.RetentionDays = 30
		changed = true
	}
	// Fight-inactivity timeout: same "0 means use the default" convention as
	// retention above (a missing field and an explicit 0 are indistinguishable
	// to the YAML decoder). Backfills configs that predate the setting so the
	// meter behaves consistently whether or not the field is present.
	if cfg.Combat.FightTimeoutSeconds == 0 {
		cfg.Combat.FightTimeoutSeconds = DefaultFightTimeoutSeconds
		changed = true
	}
	// Chat history retention: same convention as Combat — a missing/zero value
	// means "use the default" (30 days); a negative value disables the purge
	// (keep forever).
	if cfg.ChatRetentionDays == 0 {
		cfg.ChatRetentionDays = 30
		changed = true
	}
	if cfg.RaidReplay.RetentionDays == 0 {
		cfg.RaidReplay.RetentionDays = 30
		changed = true
	}
	// Log trim: same "0 means use the default" convention. WarnMB < 0 is a
	// deliberate "never warn" and is left alone.
	if cfg.LogTrim.Mode != LogTrimModeDays && cfg.LogTrim.Mode != LogTrimModeSize {
		cfg.LogTrim.Mode = LogTrimModeDays
		changed = true
	}
	if cfg.LogTrim.KeepDays <= 0 {
		cfg.LogTrim.KeepDays = DefaultLogTrimKeepDays
		changed = true
	}
	if cfg.LogTrim.KeepMB <= 0 {
		cfg.LogTrim.KeepMB = DefaultLogTrimKeepMB
		changed = true
	}
	if cfg.LogTrim.WarnMB == 0 {
		cfg.LogTrim.WarnMB = DefaultLogWarnMB
		changed = true
	}
	// TTS speaking rate: backfill configs that predate the setting so the
	// Settings slider reads 1.0 (normal speed) rather than 0. A missing field
	// and an explicit 0 are indistinguishable to the YAML decoder, and 0 is
	// not a meaningful rate, so both become the default.
	if cfg.Preferences.TTSRate == 0 {
		cfg.Preferences.TTSRate = 1.0
		changed = true
	}
	// DPS class colour palette: fill in any blank entries from the defaults so
	// upgrading users get the palette without losing per-class overrides
	// they may have set previously.
	if fillDPSColorDefaults(&cfg.DPSClassColors) {
		changed = true
	}
	// CH-chain matcher: backfill the regex and cadence so the feature has
	// sensible values whenever the user enables it. Enabled itself is left as
	// loaded (false for configs predating the feature) — it's opt-in for
	// upgrading users and on by default only for fresh installs.
	if cfg.CHChain.Pattern == "" {
		cfg.CHChain.Pattern = DefaultCHChainPattern
		changed = true
	}
	// Upgrade patterns pinned to an outdated default: configs save the
	// default verbatim, so a user who never customized theirs would
	// otherwise miss every improvement to the shipped pattern (channel
	// coverage, letter markers, …). Exact match only — anything the user
	// edited won't be in the map and stays untouched.
	if up, ok := legacyCHChainPatternUpgrades[cfg.CHChain.Pattern]; ok {
		cfg.CHChain.Pattern = up
		changed = true
	}
	// Backfill the secondary (ramp/split chain) pattern the same way so the
	// letters-only default is visible in settings before the user enables it.
	// SecondaryEnabled is left as loaded — the second chain is opt-in.
	if cfg.CHChain.SecondaryPattern == "" {
		cfg.CHChain.SecondaryPattern = DefaultCHChainSecondaryPattern
		changed = true
	} else if up, ok := legacyCHChainSecondaryUpgrades[cfg.CHChain.SecondaryPattern]; ok {
		cfg.CHChain.SecondaryPattern = up
		changed = true
	}
	if cfg.CHChain.IntervalSecs <= 0 {
		cfg.CHChain.IntervalSecs = DefaultCHChainIntervalSecs
		changed = true
	}
	// Possible-miss detection shipped after CH-chain itself, so every
	// existing config predates it. Unlike Enabled/SecondaryEnabled above,
	// this is purely additive (never changes chain matching or timer
	// creation) so it's turned on once for upgrading users too, matching the
	// fresh-install default. A later opt-out in Settings sticks because the
	// marker keeps this from running again.
	if !cfg.CHChain.PossibleMissMigrated {
		cfg.CHChain.PossibleMissEnabled = true
		cfg.CHChain.PossibleMissMigrated = true
		changed = true
	}
	// NPC overlay sections: configs that predate this preference deserialize
	// with every bool false, which would hide every section. Detect the
	// all-zero case and substitute the all-visible default so the overlay
	// keeps working after upgrade. Once the user makes any explicit choice
	// (toggling at least one section on), the struct will have a true value
	// and this branch becomes a no-op.
	if isZeroNPCOverlaySections(cfg.Preferences.NPCOverlayDashboardSections) {
		cfg.Preferences.NPCOverlayDashboardSections = DefaultNPCOverlaySections()
		changed = true
	}
	if isZeroNPCOverlaySections(cfg.Preferences.NPCOverlayPopoutSections) {
		cfg.Preferences.NPCOverlayPopoutSections = DefaultNPCOverlaySections()
		changed = true
	}
	// One-time migration for the later-added Faction section: configs written
	// before the field existed deserialize Faction=false on otherwise-populated
	// section structs (so the all-zero reset above doesn't touch them). Turn it
	// on once to match the fresh-install default, then never override the user's
	// explicit choice again.
	if !cfg.Preferences.NPCFactionSectionMigrationDone {
		cfg.Preferences.NPCOverlayDashboardSections.Faction = true
		cfg.Preferences.NPCOverlayPopoutSections.Faction = true
		cfg.Preferences.NPCFactionSectionMigrationDone = true
		changed = true
	}
	// One-time migration for the later-added Spells & Abilities section and its
	// three sub-toggles. Same pattern as Faction above: turn them on once to
	// match the fresh-install default, then never override an explicit choice.
	if !cfg.Preferences.NPCSpellsSectionMigrationDone {
		for _, s := range []*NPCOverlaySections{
			&cfg.Preferences.NPCOverlayDashboardSections,
			&cfg.Preferences.NPCOverlayPopoutSections,
		} {
			s.Spells = true
			s.SpellsProcs = true
			s.SpellsSignature = true
			s.SpellsClass = true
		}
		cfg.Preferences.NPCSpellsSectionMigrationDone = true
		changed = true
	}
	// One-time migration for the later-added Behavior section. Same pattern as
	// Faction and Spells above: turn it on once to match the fresh-install
	// default, then never override an explicit choice.
	if !cfg.Preferences.NPCBehaviorSectionMigrationDone {
		cfg.Preferences.NPCOverlayDashboardSections.Behavior = true
		cfg.Preferences.NPCOverlayPopoutSections.Behavior = true
		cfg.Preferences.NPCBehaviorSectionMigrationDone = true
		changed = true
	}
	// Same one-time pattern for the later-added Distance readout.
	if !cfg.Preferences.NPCDistanceSectionMigrationDone {
		cfg.Preferences.NPCOverlayDashboardSections.Distance = true
		cfg.Preferences.NPCOverlayPopoutSections.Distance = true
		cfg.Preferences.NPCDistanceSectionMigrationDone = true
		changed = true
	}
	// Runs after the per-section migrations above so their defaults carry over.
	if !cfg.Preferences.NPCSectionsHiddenMigrationDone {
		migrateNPCSectionsToHidden(&cfg.Preferences)
		cfg.Preferences.NPCSectionsHiddenMigrationDone = true
		changed = true
	}
	if cfg.Preferences.NPCOverlayCastRange <= 0 {
		cfg.Preferences.NPCOverlayCastRange = 200
		changed = true
	}
	if cfg.Preferences.NPCOverlayRangedRange < 0 {
		cfg.Preferences.NPCOverlayRangedRange = 0
		changed = true
	}
	if seedItemInfoOverlay(&cfg.Preferences) {
		changed = true
	}
	// Ranges became automatic by default; anyone who had typed their own keeps
	// them, as manual.
	if !cfg.Preferences.NPCRangesAutoMigrationDone {
		p := &cfg.Preferences
		if p.NPCOverlayCastRange != 200 || p.NPCOverlayRangedRange != 0 {
			p.NPCOverlayRangesManual = true
		}
		p.NPCRangesAutoMigrationDone = true
		changed = true
	}
	// Respawn-alert TTS spelling: a config saved with the exact legacy default
	// "{npc} has respawned" predates the pronunciation fix. Swap it for the
	// hyphenated form so existing users who enabled the alert stop hearing
	// "R-E-S-P-awned". Exact match only — a customized template stays untouched.
	if cfg.Preferences.RespawnAlert != nil &&
		cfg.Preferences.RespawnAlert.TTSTemplate == legacyRespawnTTSTemplate {
		cfg.Preferences.RespawnAlert.TTSTemplate = DefaultRespawnTTSTemplate
		changed = true
	}
	// Wishlist watcher: backfill template/cooldown so the feature has sensible
	// values whenever the user enables it. Enabled itself is left as loaded —
	// off by default, opt-in only.
	if cfg.Preferences.WishlistWatch.Template == "" {
		cfg.Preferences.WishlistWatch.Template = DefaultWishlistWatchTemplate
		changed = true
	}
	if cfg.Preferences.WishlistWatch.CooldownSecs == 0 {
		cfg.Preferences.WishlistWatch.CooldownSecs = DefaultWishlistWatchCooldownSecs
		changed = true
	}
	// PoP hail reminder: same backfill, same off-by-default Enabled.
	if cfg.Preferences.PoPHailReminder.Template == "" {
		cfg.Preferences.PoPHailReminder.Template = DefaultPoPHailReminderTemplate
		changed = true
	}
	if cfg.Preferences.PoPHailReminder.CooldownSecs == 0 {
		cfg.Preferences.PoPHailReminder.CooldownSecs = DefaultPoPHailReminderCooldownSecs
		changed = true
	}
	return changed
}

func isZeroNPCOverlaySections(s NPCOverlaySections) bool {
	return !s.Identity && !s.Combat && !s.Resists && !s.Attributes &&
		!s.SpecialAbilities && !s.Faction
}

// fillDPSColorDefaults populates any empty hex fields with the corresponding
// default. Returns true when at least one field was changed.
func fillDPSColorDefaults(c *DPSClassColors) bool {
	d := DefaultDPSClassColors()
	changed := false
	pairs := []struct {
		dst *string
		def string
	}{
		{&c.Warrior, d.Warrior},
		{&c.Cleric, d.Cleric},
		{&c.Paladin, d.Paladin},
		{&c.Ranger, d.Ranger},
		{&c.ShadowKnight, d.ShadowKnight},
		{&c.Druid, d.Druid},
		{&c.Monk, d.Monk},
		{&c.Bard, d.Bard},
		{&c.Rogue, d.Rogue},
		{&c.Shaman, d.Shaman},
		{&c.Necromancer, d.Necromancer},
		{&c.Wizard, d.Wizard},
		{&c.Magician, d.Magician},
		{&c.Enchanter, d.Enchanter},
		{&c.Beastlord, d.Beastlord},
		{&c.Unknown, d.Unknown},
	}
	for _, p := range pairs {
		if *p.dst == "" {
			*p.dst = p.def
			changed = true
		}
	}
	return changed
}

// Get returns a copy of the current config.
func (m *Manager) Get() Config {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg
}

// Update replaces the current config with c and persists it to disk.
func (m *Manager) Update(c Config) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cfg = c
	return m.save()
}

// Modify applies mutate to the live config under the manager lock, then
// persists it. Unlike Get()+Update() (a read-copy, then a wholesale replace),
// the read-modify-write is atomic — so concurrent backend writers (roll-tracker
// persist, character auto-detect, …) can no longer clobber each other's fields
// by writing back a stale copy.
func (m *Manager) Modify(mutate func(*Config)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	mutate(&m.cfg)
	return m.save()
}

// save writes the current config to disk (must be called with m.mu held).
// It normalizes the TTS pronunciation list first, so API saves (Update and
// Modify both land here) store the same form a reload would.
func (m *Manager) save() error {
	m.cfg.Preferences.TTSPronunciations = normalizeTTSPronunciations(m.cfg.Preferences.TTSPronunciations)
	return WriteFile(m.path, m.cfg)
}

// WriteFile atomically writes cfg as YAML to path. Exported so other packages
// (e.g. appbackup, applying an imported config.yaml) can persist a Config
// without needing a full Manager lifecycle.
//
// The write is atomic: marshal to a temp file in the same directory, then
// os.Rename over the target. A crash / power loss / disk-full mid-write can
// then only leave a stray temp file — never a truncated config.yaml that
// fails to parse on next launch and blocks startup.
func WriteFile(path string, cfg Config) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := yaml.Marshal(&cfg)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".config-*.yaml.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	// Best-effort cleanup if we bail before the rename succeeds.
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

// Path returns the path to the config file on disk.
func (m *Manager) Path() string { return m.path }

// defaultPath returns ~/.pq-companion/config.yaml.
func defaultPath() (string, error) {
	home, err := apphome.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "config.yaml"), nil
}

// DefaultExpiredKeepMins is how long a kept-expired timer lingers when the
// user hasn't set a Buff/Detrimental cap (see SpellTimerSettings).
const DefaultExpiredKeepMins = 60

// ExpiredKeep returns how long an expired timer for spellName should linger
// before being dropped: a per-spell override when one is configured, else the
// Buff or Detrimental cap (detrimental selects which), else
// DefaultExpiredKeepMins.
func (s SpellTimerSettings) ExpiredKeep(spellName string, detrimental bool) time.Duration {
	for name, mins := range s.ExpiredKeepOverrides {
		if strings.EqualFold(name, spellName) {
			return time.Duration(max(mins, 0)) * time.Minute
		}
	}
	mins := s.BuffExpiredKeepMins
	if detrimental {
		mins = s.DetrimExpiredKeepMins
	}
	if mins <= 0 {
		mins = DefaultExpiredKeepMins
	}
	return time.Duration(mins) * time.Minute
}

// Detrimental spell override modes (see Preferences.DetrimSpellOverrides).
const (
	DetrimOverrideMute = "mute"
	DetrimOverrideHide = "hide"
)

// DetrimSpellOverride returns the override mode ("mute", "hide", or "" for none)
// configured for a detrimental spell name, matched case-insensitively.
func (p Preferences) DetrimSpellOverride(spellName string) string {
	for name, mode := range p.DetrimSpellOverrides {
		if strings.EqualFold(name, spellName) {
			return mode
		}
	}
	return ""
}
