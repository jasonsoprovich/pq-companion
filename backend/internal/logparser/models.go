// Package logparser implements a real-time EverQuest log file tailer and
// event parser. It watches the active character's log file, reads new lines
// as they appear, and dispatches typed LogEvent values to a caller-supplied
// handler function.
package logparser

import "time"

// EventType identifies the class of a parsed log event.
type EventType string

const (
	// EventRaw is a fallback type for a log line that carries a valid EQ
	// timestamp but matches no known event pattern. It is never produced by
	// the live tailer (which only emits classified events) — it exists so the
	// out-of-game log browser can surface every line of a file (chat, system
	// messages, emotes, etc.), not just the classified subset.
	EventRaw EventType = "log:raw"

	// EventZone is emitted when the player changes zones.
	EventZone EventType = "log:zone"

	// EventCombatHit is emitted when a hit lands (player → NPC or NPC → player).
	EventCombatHit EventType = "log:combat_hit"

	// EventCombatMiss is emitted when an attack misses, is dodged, or is parried.
	EventCombatMiss EventType = "log:combat_miss"

	// EventSpellCast is emitted when the player begins casting a spell.
	EventSpellCast EventType = "log:spell_cast"

	// EventSpellInterrupt is emitted when a spell cast is interrupted.
	EventSpellInterrupt EventType = "log:spell_interrupt"

	// EventSpellResist is emitted when the target resists a spell.
	EventSpellResist EventType = "log:spell_resist"

	// EventSpellFade is emitted when a spell effect wears off.
	EventSpellFade EventType = "log:spell_fade"

	// EventSpellFadeFrom is emitted when a spell effect fades from a specific
	// target (e.g. "Tashanian effect fades from Soandso.").
	EventSpellFadeFrom EventType = "log:spell_fade_from"

	// EventSpellDidNotTakeHold is emitted when a spell the player just cast
	// fails to take effect because a stronger version is already on the target
	// (e.g. casting Major Shielding when Greater Shielding is already up).
	// EQ does not include the spell name in this message — consumers must
	// correlate with the most recent EventSpellCast.
	EventSpellDidNotTakeHold EventType = "log:spell_did_not_take_hold"

	// EventSpellLanded is emitted when a log line matches a spell's cast_on_you
	// or cast_on_other text — i.e. the spell actually took effect on a target.
	// This is the authoritative signal for starting a spell timer (the
	// EventSpellCast "begin casting" event only signals an attempt).
	EventSpellLanded EventType = "log:spell_landed"

	// EventDeath is emitted when the player is slain.
	EventDeath EventType = "log:death"

	// EventKill is emitted when a mob is slain by the player or a group member.
	EventKill EventType = "log:kill"

	// EventHeal is emitted when a heal lands (player → target or target → player).
	EventHeal EventType = "log:heal"

	// EventConsidered is emitted when the player /con's a target and EQ prints
	// the disposition message (e.g. "a gnoll regards you as an ally.").
	EventConsidered EventType = "log:considered"

	// EventPetOwner is emitted when a pet announces its owner. EQ prints this
	// canonical line when a charm spell binds an NPC to a player ("Kebartik
	// says 'My leader is Kildrey.'"). Consumers map the pet name to the owner
	// so that pet damage can be rolled up under the owning player.
	EventPetOwner EventType = "log:pet_owner"

	// EventIllusionFade is emitted when the active player's illusion buff
	// drops, via either of EQ's two end-of-illusion messages:
	//   "Your illusion fades."         (natural end / dispel)
	//   "You forget Illusion: <Race>." (buff cleared / removed)
	// EQ does not name the specific illusion in either message; consumers
	// remove every active "Illusion: …" timer on the active player.
	EventIllusionFade EventType = "log:illusion_fade"

	// EventCritHit is emitted when an actor scores a critical hit — melee
	// ("Sandrian Scores a critical hit!(62)" → "Sandrian slashes Zun Thall
	// for 62 points of damage.") or spell ("Narya delivers a critical blast!
	// (274)" → "Narya hit Zun Thall for 274 points of non-melee damage.").
	// Project Quarm / EQMac log the announcement on its own line preceding the
	// damage line. Consumers correlate by actor + amount to flag the matching
	// CombatHit as a crit; a standalone count of crits per actor is also useful
	// for stats.
	EventCritHit EventType = "log:crit_hit"

	// EventCharmedPet is emitted when a charmed NPC sends a tell to its
	// owner naming itself as the pet — the canonical "Attacking X Master."
	// line that charmed pets produce when given an attack order. Unlike
	// summoned pets (which announce "X says 'My leader is Y.'"), charmed
	// pets never name their owner in plain text, but the "tells you …
	// Master." phrasing is unambiguous: that pet belongs to the active
	// character. Consumers bind the pet to the active character's name.
	EventCharmedPet EventType = "log:charmed_pet"

	// EventCharmBroken is emitted on the active character's "Your charm
	// spell has worn off." line — releases every currently-charmed pet
	// from the owner mapping so its post-break attacks don't keep rolling
	// up under the player.
	EventCharmBroken EventType = "log:charm_broken"

	// EventTaunt is emitted on a successful-taunt emote — a public NPC "say"
	// naming the player who taunted (visible to everyone in range). Used by the
	// raid threat estimator to model taunt (top-of-list + 10).
	EventTaunt EventType = "log:taunt"

	// EventFeignDeath is emitted on the active character's "You feign death."
	// line (monk / shadow knight). A successful feign wipes the character's
	// hate, so consumers that track personal threat reset on it. Carries no
	// data.
	EventFeignDeath EventType = "log:feign_death"

	// EventRollAnnounce is emitted when EQ logs the first line of a /random
	// result: "**A Magic Die is rolled by <Name>." It carries only the
	// roller's name — the range and value arrive on the next line as
	// EventRollResult.
	EventRollAnnounce EventType = "log:roll_announce"

	// EventRollResult is emitted when EQ logs the second line of a /random
	// result: "**It could have been any number from N to M, but this time
	// it turned up a V." Consumers correlate this with the immediately
	// preceding EventRollAnnounce (same timestamp, no other log lines
	// interleave between them).
	EventRollResult EventType = "log:roll_result"

	// EventVerifiedPlayer is emitted when a chat line proves an entity is
	// another player (`X tells the guild/raid/group/you, '…'`). Used by
	// the combat tracker to disambiguate single-word boss names from
	// player names when routing third-party damage events: if one side of
	// a hit is a verified player and the other isn't, the other is the
	// NPC. EQ NPCs never use guild/raid/group/tell channels, so this
	// signal is unambiguous.
	EventVerifiedPlayer EventType = "log:verified_player"

	// EventWhoEntry is emitted for each player row that appears in a
	// `/who` or `/who all` response. The active zone at the time of the
	// log line is stamped on the data so consumers can persist
	// last-seen-in-zone for each sighted player.
	EventWhoEntry EventType = "log:who_entry"

	// EventWhoSummary is emitted on the trailing summary line of a /who
	// block ("There are N players in <Zone>.") so consumers can apply the
	// definitive zone name to every entry from the preceding block. This
	// is more reliable than tracking zone state from EventZone alone —
	// the summary fires on every /who whether or not we've seen the
	// player zone yet (e.g. backend started mid-session).
	EventWhoSummary EventType = "log:who_summary"

	// EventGuildStat is emitted by the `/guildstat` chat reply line
	// ("Osui is a member of Seekers of Souls."). Lets the player tracker
	// fill in guild membership for the targeted player without waiting
	// for a /who with guild visible.
	EventGuildStat EventType = "log:guild_stat"

	// EventSkillUp is emitted on "You have become better at <Skill>! (<rank>)".
	// Feeds the per-character Skill Tracker with the new skill value.
	EventSkillUp EventType = "log:skill_up"

	// EventFactionChanged is emitted on "Your faction standing with <Faction>
	// got better/worse." EQ fires one line per affected faction at the same
	// timestamp as the triggering kill, quest turn-in, or hail — the line
	// carries no numeric amount, only the faction name and direction. Also
	// emitted (AtCap set) for "...could not possibly get any better/worse."
	EventFactionChanged EventType = "log:faction_changed"

	// EventRogueEvade is emitted on the active character's "You duck away from
	// the main combat." line — a successful Rogue Evade (Hide used in combat
	// with /attack off against an engaged NPC target). EQMacEmu's
	// Mob::RogueEvade sets the rogue's hate on that mob to a random 40-70% of
	// its current value (floored at 100), a self-only SimpleMessage never seen
	// by anyone else's log — so only the personal threat meter can model it.
	// Carries no data; the failure message ("Your attempts at ducking away
	// from combat fail.") changes nothing and isn't modelled.
	EventRogueEvade EventType = "log:rogue_evade"

	// EventNPCDialogue is emitted on a generic "<Name> says, '<text>'" log
	// line — an NPC's spoken response to a hail, keyword, or item turn-in.
	// This is the flavor-text half of a quest hand-in: EQ never logs which
	// quest branch fired or its numeric faction reward, only the spoken
	// text and (separately) direction-only EventFactionChanged lines at the
	// same timestamp. Consumers match Text against the quest-script
	// dialogue extracted into quest_sources.json to recover the exact
	// faction deltas that branch applies. Also fires for ordinary player
	// /say chat (verb conjugation "says" is shared) — harmless, since a
	// player name essentially never matches a quest NPC's full name.
	EventNPCDialogue EventType = "log:npc_dialogue"

	// EventLevelChange is emitted on "You have gained a level! Welcome to
	// level <N>!", its multi-level variant ("You have gained <N> levels!
	// Welcome to level <M>!"), and "You LOST a level! You are now level
	// <N>!". Delta is positive for a gain, negative for a level drain; Level
	// is always the resulting level.
	EventLevelChange EventType = "log:level_change"

	// EventAAGain is emitted on "You have gained an ability point!  You now
	// have <N> ability point(s)." (note the double space after the first
	// "!" in the client string). Points is the character's unspent AA pool
	// after the gain, not a cumulative total — it falls again once spent.
	EventAAGain EventType = "log:aa_gain"

	// EventSpellScribed is emitted on "You have finished scribing <Spell>."
	EventSpellScribed EventType = "log:spell_scribed"

	// EventDamageShield is emitted on one of the flavor lines EQ prints
	// immediately after a damage-shield hit lands on Target: "was pierced by
	// thorns.", "was burned.", "was tormented.", or "was chilled to the bone."
	// (eqstr 12134/12136/12138/12140). It always follows the "X hit Y for N
	// points of non-melee damage." / "Y was hit by non-melee for N points of
	// damage." line for the same hit — consumers that credit that preceding
	// line as spell damage/hate use this event to retract the credit, since a
	// damage shield's damage is real but generates no hate for its wearer.
	EventDamageShield EventType = "log:damage_shield"
)

// LogEvent is the parsed representation of a single EQ log line.
type LogEvent struct {
	Type      EventType   `json:"type"`
	Timestamp time.Time   `json:"timestamp"`
	Message   string      `json:"message"`
	Data      interface{} `json:"data,omitempty"`
	// Seq is the live tailer's sequence number for the log line this event
	// came from, shared with that line's raw-line dispatch (see
	// Tailer.SetBatchHooks). 0 for replayed or synthesised events.
	Seq uint64 `json:"-"`
}

// ZoneData is the structured payload for EventZone.
type ZoneData struct {
	ZoneName string `json:"zone_name"`
}

// CombatHitData is the structured payload for EventCombatHit.
type CombatHitData struct {
	// Actor is "You" for player-initiated hits, or the NPC display name.
	Actor string `json:"actor"`
	// Skill is the attack verb (slash, pierce, bash, hit, etc.) or a generic
	// damage-source label ("spell", "dot") when the line is a non-melee form.
	Skill string `json:"skill"`
	// Target is the entity that was hit.
	Target string `json:"target"`
	// Damage is the number of hit points dealt.
	Damage int `json:"damage"`
	// SpellName is the originating spell for spell- or DoT-tick damage. Empty
	// for melee hits and for non-melee lines that omit the spell name (e.g.
	// the bare "X was hit by non-melee for N" form).
	SpellName string `json:"spell_name,omitempty"`
}

// CombatMissData is the structured payload for EventCombatMiss.
type CombatMissData struct {
	// Actor is "You" or the NPC name that attempted the attack.
	Actor string `json:"actor"`
	// Target is the entity that was targeted.
	Target string `json:"target"`
	// MissType describes how the attack failed (miss, dodge, parry, riposte, block).
	MissType string `json:"miss_type"`
}

// SpellCastData is the structured payload for EventSpellCast.
type SpellCastData struct {
	SpellName string `json:"spell_name"`
}

// SpellInterruptData is the structured payload for EventSpellInterrupt.
type SpellInterruptData struct {
	SpellName string `json:"spell_name"`
}

// SpellResistData is the structured payload for EventSpellResist.
type SpellResistData struct {
	SpellName string `json:"spell_name"`
}

// SpellFadeData is the structured payload for EventSpellFade.
type SpellFadeData struct {
	SpellName string `json:"spell_name"`
}

// SpellFadeFromData is the structured payload for EventSpellFadeFrom.
type SpellFadeFromData struct {
	SpellName  string `json:"spell_name"`
	TargetName string `json:"target_name"`
}

// SpellDidNotTakeHoldData is the structured payload for EventSpellDidNotTakeHold.
// EQ's "did not take hold" message carries no spell name — the empty struct
// signals the event type only and consumers correlate with the most recent
// cast event themselves.
type SpellDidNotTakeHoldData struct{}

// SpellLandedKind discriminates the two cast-text variants:
//
//	"you"   — line matched cast_on_you (the active player is the target)
//	"other" — line matched cast_on_other (TargetName is the captured name)
type SpellLandedKind string

const (
	SpellLandedKindYou   SpellLandedKind = "you"
	SpellLandedKindOther SpellLandedKind = "other"
)

// SpellLandedCandidate is one possible (id, name) pair when a cast line is
// ambiguous — multiple spells share identical cast text (e.g. 17 distinct
// spells all log "Your eyes tingle." on land). The engine resolves these
// against its lastCastSpell record.
type SpellLandedCandidate struct {
	SpellID   int    `json:"spell_id"`
	SpellName string `json:"spell_name"`
}

// SpellLandedData is the structured payload for EventSpellLanded.
//
// When the cast text uniquely identifies a spell, SpellID and SpellName are
// populated and Candidates is empty. When multiple spells share the text,
// SpellID is 0, SpellName is empty, and every candidate is listed. TargetName
// is empty for SpellLandedKindYou (the active character is the implicit
// target) and the captured name for SpellLandedKindOther.
type SpellLandedData struct {
	Kind       SpellLandedKind        `json:"kind"`
	SpellID    int                    `json:"spell_id"`
	SpellName  string                 `json:"spell_name"`
	TargetName string                 `json:"target_name"`
	Candidates []SpellLandedCandidate `json:"candidates,omitempty"`
}

// DeathData is the structured payload for EventDeath.
type DeathData struct {
	SlainBy string `json:"slain_by"`
}

// KillData is the structured payload for EventKill.
type KillData struct {
	Killer string `json:"killer"` // "You" or the player's name
	Target string `json:"target"` // the mob that was slain
}

// HealData is the structured payload for EventHeal.
type HealData struct {
	// Actor is "You" for player-cast heals, or the healer's name.
	Actor string `json:"actor"`
	// Target is the entity that was healed. "You" means the player was healed.
	Target string `json:"target"`
	// Amount is the number of hit points restored.
	Amount int `json:"amount"`
}

// FactionBucket is one of EQ classic's nine faction disposition ranges, as
// shown by /con. Ordered worst (Scowling) to best (Ally) — index order in
// FactionBucketOrder matches the classic in-game scale so consumers can
// render a 9-segment bar.
type FactionBucket string

const (
	BucketScowling     FactionBucket = "scowling"
	BucketThreatening  FactionBucket = "threatening"
	BucketDubious      FactionBucket = "dubious"
	BucketApprehensive FactionBucket = "apprehensive"
	BucketIndifferent  FactionBucket = "indifferent"
	BucketAmiable      FactionBucket = "amiable"
	BucketKindly       FactionBucket = "kindly"
	BucketWarmly       FactionBucket = "warmly"
	BucketAlly         FactionBucket = "ally"
)

// FactionBucketOrder is the classic EQ faction scale, worst to best — mirrors
// frontend/src/lib/factionBuckets.ts BUCKET_ORDER, keep in sync.
var FactionBucketOrder = []FactionBucket{
	BucketScowling, BucketThreatening, BucketDubious, BucketApprehensive,
	BucketIndifferent, BucketAmiable, BucketKindly, BucketWarmly, BucketAlly,
}

// FactionBucketForLevel maps a numeric consider faction level (1 ally ..
// 9 scowls, as the proposed Zeal consider message reports it) to its bucket,
// or "" for a value outside 1..9.
func FactionBucketForLevel(level int) FactionBucket {
	if level < 1 || level > len(FactionBucketOrder) {
		return ""
	}
	// FactionBucketOrder runs worst to best; the level runs best to worst.
	return FactionBucketOrder[len(FactionBucketOrder)-level]
}

// FactionLevel is the inverse of FactionBucketForLevel: 1 for ally .. 9 for
// scowling, 0 for an unknown bucket.
func FactionLevel(b FactionBucket) int {
	for i, ob := range FactionBucketOrder {
		if ob == b {
			return len(FactionBucketOrder) - i
		}
	}
	return 0
}

// ConsideredData is the structured payload for EventConsidered.
type ConsideredData struct {
	// TargetName is the NPC display name as it appeared in the /con output.
	TargetName string `json:"target_name"`
	// Disposition is the raw captured disposition clause (e.g. "regards you
	// indifferently", "regards you as an ally"), trimmed of surrounding
	// whitespace. Empty if the regex somehow captured nothing (shouldn't
	// happen — kept only as a defensive fallback).
	Disposition string `json:"disposition,omitempty"`
	// Bucket is Disposition classified into one of the nine classic faction
	// buckets, or "" if no known keyword matched.
	Bucket FactionBucket `json:"bucket,omitempty"`
}

// PetOwnerData is the structured payload for EventPetOwner. The pet announced
// the binding by saying "My leader is <owner>." — Pet is the speaker, Owner
// is the named leader. Owner may be "You" if the active character charmed the
// pet (EQ does not differentiate; consumers can match Owner against the
// character name).
type PetOwnerData struct {
	Pet   string `json:"pet"`
	Owner string `json:"owner"`
}

// TauntData is the structured payload for EventTaunt: the mob that emitted the
// successful-taunt emote and the player who taunted it (clean name).
type TauntData struct {
	Mob     string `json:"mob"`
	Taunter string `json:"taunter"`
}

// IllusionFadeData carries no data — both EQ illusion-end messages omit the
// race, so consumers handle this by removing every illusion timer on the
// active player.
type IllusionFadeData struct{}

// RogueEvadeData carries no data — see EventRogueEvade.
type RogueEvadeData struct{}

// CritHitData is the structured payload for EventCritHit. PQ's "Scores a
// critical hit!(N)" line names only the actor and the crit damage amount —
// the target and skill are inferred from the immediately-following CombatHit
// from the same actor whose damage matches.
type CritHitData struct {
	Actor  string `json:"actor"`
	Damage int    `json:"damage"`
}

// CharmedPetData is the structured payload for EventCharmedPet. The pet
// name is what the log line names as the speaker of "Attacking X Master.";
// the owner is always the active character (charmed-pet tells are sent to
// the charmer, who is the player).
type CharmedPetData struct {
	Pet string `json:"pet"`
}

// RollAnnounceData is the structured payload for EventRollAnnounce — the
// name of the player who triggered a /random.
type RollAnnounceData struct {
	Roller string `json:"roller"`
}

// RollResultData is the structured payload for EventRollResult — the range
// and outcome of a /random. The roller is named on the preceding
// EventRollAnnounce; consumers pair the two by adjacency.
type RollResultData struct {
	Min   int `json:"min"`
	Max   int `json:"max"`
	Value int `json:"value"`
	// Roller is set only on Zeal's abbreviated one-line roll
	// ("[1-100]: 57 rolled by Bob."), which has no announce line.
	Roller string `json:"roller,omitempty"`
}

// VerifiedPlayerData is the structured payload for EventVerifiedPlayer.
// Carries the speaker name from a chat-channel line so the tracker can
// add it to its verified-player set.
type VerifiedPlayerData struct {
	Name string `json:"name"`
}

// WhoEntryData is the structured payload for EventWhoEntry. Captures one
// row from a `/who` listing. Anonymous players have Anonymous=true and
// Level=0, Class/Race="" — consumers retain previously-seen non-anonymous
// values rather than overwriting them with empty data.
type WhoEntryData struct {
	Name      string `json:"name"`
	Level     int    `json:"level"` // 0 when anonymous
	Class     string `json:"class"` // empty when anonymous
	Race      string `json:"race"`  // empty when not present
	Guild     string `json:"guild"` // empty when not present / hidden
	Anonymous bool   `json:"anonymous"`
	LFG       bool   `json:"lfg"`
	AFK       bool   `json:"afk"`
	// Zone is the active zone at the time of the line, stamped by the
	// parser from the most recent EventZone. Empty if no zone change has
	// been observed yet this session.
	Zone string `json:"zone"`
}

// WhoSummaryData is the structured payload for EventWhoSummary. The Zone
// field is the authoritative zone name from the /who block's trailing
// "There are N players in <Zone>." line.
type WhoSummaryData struct {
	Zone string `json:"zone"`
}

// GuildStatData is the structured payload for EventGuildStat. Captures the
// reply line from /guildstat: "<Player> is a member of <Guild>."
type GuildStatData struct {
	Player string `json:"player"`
	Guild  string `json:"guild"`
}

// SkillUpData is the structured payload for EventSkillUp, parsed from
// "You have become better at <Skill>! (<rank>)". SkillName is the in-game
// display name (e.g. "1H Blunt", "Dual Wield"); Rank is the new skill value.
type SkillUpData struct {
	SkillName string `json:"skill_name"`
	Rank      int    `json:"rank"`
}

// FactionChangedData is the structured payload for EventFactionChanged.
// Direction is "better" or "worse" — EQ never logs the point amount.
// AtCap marks the "could not possibly get any better/worse" form: nothing
// changed, and the character's personal faction is exactly at the faction's
// max_cap (better) or min_cap (worse).
type FactionChangedData struct {
	Faction   string `json:"faction"`
	Direction string `json:"direction"`
	AtCap     bool   `json:"at_cap,omitempty"`
}

// NPCDialogueData is the structured payload for EventNPCDialogue.
type NPCDialogueData struct {
	NPCName string `json:"npc_name"`
	Text    string `json:"text"`
}

// LevelChangeData is the structured payload for EventLevelChange.
type LevelChangeData struct {
	Level int `json:"level"`
	Delta int `json:"delta"` // positive for a gain, negative for a level-drain loss
}

// AAGainData is the structured payload for EventAAGain. Points is the
// unspent AA pool reported by the client, not a running total.
type AAGainData struct {
	Points int `json:"points"`
}

// SpellScribedData is the structured payload for EventSpellScribed.
type SpellScribedData struct {
	SpellName string `json:"spell_name"`
}

// DamageShieldData is the structured payload for EventDamageShield. Target is
// the entity the flavor line named as struck (canonicalized the same way as
// CombatHitData.Target so name-keyed lookups match).
type DamageShieldData struct {
	Target string `json:"target"`
}
