package logparser

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// tsLayout is the Go time layout for EQ log timestamps.
// EQ uses ctime()-style formatting: [Mon Jan _2 15:04:05 2006]
// _2 handles space-padded single-digit days (e.g., " 3") and two-digit days.
// EQ writes the player's local time with no timezone marker, so parsing must
// use ParseInLocation(time.Local) — bare time.Parse would assume UTC and put
// every event hours into the past for any non-UTC player, causing freshly
// created spell timers to be pruned as already-expired.
const tsLayout = "[Mon Jan _2 15:04:05 2006]"

// tsLen is the fixed character length of an EQ log timestamp.
// "[Mon Apr 13 06:00:00 2026]" = 26 chars, followed by a space.
const tsLen = 26

var (
	// Zone change: "You have entered The North Karana."
	reZone = regexp.MustCompile(`^You have entered (.+)\.$`)

	// Spell begin casting: "You begin casting Mesmerization." Bards use a
	// different verb — "You begin singing Selo's Accelerando." — emitted by
	// the EQMacEmu server (zone/bardsong.cpp) for any IsBardSong spell. The
	// app needs to recognise both so the timer engine sees a bard's
	// EventSpellCast and can satisfy the cast-by-me filter on detrimental
	// songs (Chords of Dissonance, Largo's Melodic Binding, etc.) and the
	// ambiguous-cast disambiguation for shared-text song buffs.
	reSpellCast = regexp.MustCompile(`^You begin (?:casting|singing) (.+)\.$`)

	// Spell interrupted: "Your spell is interrupted." or
	// "Your <SpellName> spell is interrupted."
	reSpellInterruptNamed   = regexp.MustCompile(`^Your (.+) spell is interrupted\.$`)
	reSpellInterruptGeneric = regexp.MustCompile(`^Your spell is interrupted\.$`)

	// Spell resist: "Your target resisted the Mesmerization spell."
	reSpellResist = regexp.MustCompile(`^Your target resisted the (.+) spell\.$`)

	// Spell fade: "Your Mesmerization spell has worn off."
	reSpellFade = regexp.MustCompile(`^Your (.+) spell has worn off\.$`)

	// Spell fade from target: "Tashanian effect fades from Soandso."
	reSpellFadeFrom = regexp.MustCompile(`^(.+) effect fades from (.+)\.$`)

	// Spell did not take hold — buff overwritten by a stronger version.
	// Two known variants:
	//   "Your spell did not take hold."
	//   "Your spell did not take hold on your target."
	// EQ does not include the spell name; consumers correlate with the most
	// recent cast. A charm that can't take hold logs its own line instead:
	//   "This NPC cannot be charmed." (already charmed, e.g. your own pet
	//     recharmed before the charm breaks, or charm-immune)
	//   "You cannot have more than one pet at a time."
	reSpellDidNotTakeHold = regexp.MustCompile(`^(?:Your spell did not take hold(?: on your target)?` +
		`|This NPC cannot be charmed|You cannot have more than one pet at a time)\.$`)

	// Combat — player hits NPC:
	// "You slash a gnoll for 150 points of damage."
	// The verb group tries known multi-word special-attack names first, else
	// falls back to a single word for an ordinary weapon-skill verb. Without
	// the multi-word alternatives, a single \w+ swallows only the first word
	// of a two-word verb and the rest gets prepended to the target — e.g.
	// "You harm touch Griklor for 500 points of damage." would otherwise parse
	// as Skill="harm", Target="touch Griklor", losing the mob entirely.
	reYouHit = regexp.MustCompile(`^You (harm touch|flying kick|dragon punch|eagle strike|tiger claw|round kick|\w+) (.+) for (\d+) points? of damage\.$`)

	// Combat — NPC hits player:
	// "A gnoll slashes you for 50 points of damage."
	// "A wolf bites YOU for 10 points of damage." (Project Quarm / EQMac
	// emit "YOU" all-caps for incoming hits.)
	// The verb is conjugated with an -s/-es suffix when an NPC hits you.
	reNPCHitYou = regexp.MustCompile(`^(.+?) (?:\w+) [Yy][Oo][Uu] for (\d+) points? of damage\.$`)

	// Combat — third-party hit: another player (or NPC) hits a target that is
	// not the player. The actor can be multi-word ("Enchanted Golem",
	// "Sambata Tribal Member", "an enchanted golem"), so we anchor on a
	// known attack verb instead of assuming a single-word actor.
	// Examples:
	//   "Playerone slashes a gnoll for 75 points of damage."
	//   "Enchanted Golem hits Tank for 50 points of damage."
	//   "an enchanted golem slashes Hakammer for 100 points of damage."
	// Ranged attacks use their own verbs ("Playertwo shoots a gnoll for 245
	// points of damage."); without them a ranger's bow damage never reaches
	// another player's meter.
	// Checked after reYouHit and reNPCHitYou so those take priority.
	reThirdPartyHit = regexp.MustCompile(`^(.+?) (slashes|slices|crushes|pierces|bashes|punches|kicks|slams|bites|mauls|claws|gores|stings|jabs|gouges|smashes|hits|strikes|backstabs|throws|shoots|fires|flings|chops|stabs|rends|frenzies on) (.+?) for (\d+) points? of damage\.$`)

	// Combat — player misses NPC: "You try to slash a gnoll, but miss!"
	reYouMiss = regexp.MustCompile(`^You try to (\w+) (.+?), but miss!$`)

	// Combat — NPC misses player: "A gnoll tries to slash you, but misses!"
	// PQ/EQMac uses "YOU" all-caps for the player target.
	reNPCMissYou = regexp.MustCompile(`^(.+?) tries to \w+ [Yy][Oo][Uu], but misses?!$`)

	// Non-melee damage — player's spell hits target (EQ passive form seen in own log):
	// "a giant wasp drone was hit by non-melee for 4 points of damage."
	reTargetHitNonMelee = regexp.MustCompile(`^(.+?) was hit by non-melee for (\d+) points? of damage\.$`)

	// Non-melee damage — named actor hits named target (other players' / NPCs' spells):
	// "Takkisina hit a temple skirmisher for 18 points of non-melee damage."
	// "A Shissar Arch Arcanist hit Takkisina for 640 points of non-melee damage."
	reNonMeleeHit = regexp.MustCompile(`^(.+?) hit (.+) for (\d+) points? of non-melee damage\.$`)

	// Damage-shield flavor line — EQ prints this immediately after a damage
	// shield's non-melee hit line for the same target, naming the shield's
	// flavor (thorns/fire/torment/cold). It carries no actor or amount; it
	// exists purely as the retraction signal for the hate the preceding
	// non-melee line would otherwise be credited (see EventDamageShield):
	//   "Eom Thall Xakra was pierced by thorns."
	//   "Gonobab was burned."
	//   "Chetari Courier was tormented."
	// "chilled to the bone" (eqstr 12140) is the fourth known flavor; not yet
	// seen in a captured log but included for completeness.
	reDamageShieldFlavor = regexp.MustCompile(`^(.+?) was (?:pierced by thorns|burned|tormented|chilled to the bone)\.$`)

	// DoT tick — Project Quarm / EQMac log only the local player's own DoTs
	// in this format; ticks from other casters are server-side and never
	// appear in this log file. The spell name is always present, so no
	// "recently cast" cache lookup is needed.
	//   "Pli Thall Xakra has taken 48 damage from your Asphyxiate."
	reDoTTickFromYou = regexp.MustCompile(`^(.+?) has taken (\d+) damage from your (.+)\.$`)

	// Critical hit announcement — emitted on its own line immediately before
	// the matching damage line, e.g.:
	//   "Sandrian Scores a critical hit!(62)"
	//   "Sandrian slashes Zun Thall for 62 points of damage."
	// Consumers correlate by actor name and amount.
	reCritHit = regexp.MustCompile(`^(\w+) Scores a critical hit!\((\d+)\)$`)

	// Critical spell hit announcement — the spell-damage analogue of the melee
	// crit line. Emitted immediately before the matching non-melee damage line:
	//   "Narya delivers a critical blast! (274)"
	//   "Narya hit Zun Thall for 274 points of non-melee damage."
	// The self form uses a different verb conjugation:
	//   "You deliver a critical blast! (274)"
	//   "You hit Zun Thall for 274 points of non-melee damage."
	// Both correlate with the next non-melee CombatHit from the same actor.
	reCritBlast     = regexp.MustCompile(`^(\w+) delivers a critical blast! \((\d+)\)$`)
	reCritBlastSelf = regexp.MustCompile(`^You deliver a critical blast! \((\d+)\)$`)

	// Charmed pet tell — the canonical EQ pattern where a charmed pet
	// reports its current attack target back to its charmer. Universal
	// phrasing on Project Quarm: "<pet> tells you, 'Attacking <target>
	// Master.'". Unlike summoned pets (which announce "My leader is X."),
	// charmed pets never name their owner — the "tells you" channel is
	// itself the binding signal (only the charmer receives the tell).
	reCharmedPetTell = regexp.MustCompile(`^(.+?) tells you, 'Attacking .+ Master\.?'$`)

	// Charm-broken announcement — the active character's charm spell wore
	// off. Triggers cleanup of every currently-charmed-pet binding so a
	// hostile re-aggro from the former pet isn't mis-credited to the
	// player.
	reCharmBroken = regexp.MustCompile(`^Your charm spell has worn off\.$`)
	reFeignDeath  = regexp.MustCompile(`^You feign death\.$`)

	// Successful Rogue Evade — Hide used in combat (/attack off) against an
	// engaged NPC target. Self-only message (SimpleMessage, never broadcast),
	// so only the active character's own log ever shows it. See
	// EventRogueEvade.
	reRogueEvade = regexp.MustCompile(`^You duck away from the main combat\.$`)

	// Player-verification chat patterns. Anything matching one of these
	// proves the speaker is another player: NPCs in EQ never use the
	// guild/raid/group channels or send tells. Used by the combat
	// tracker to disambiguate single-word boss names (Zlandicar, Naggy,
	// Vox) from player names when routing third-party damage.
	//
	// Captures the single-word player name before "tells …"; multi-word
	// "tells" (e.g. a charmed pet's "Attacking X Master.") naturally
	// fails the single-word anchor.
	reVerifiedPlayerTell = regexp.MustCompile(`^(\w+) tells (?:the guild|the raid|the group|you|fellowship|out of character|auction|shout),`)

	// /con output — EQ's consider system. The NPC name precedes a fixed set of
	// disposition phrases. Project Quarm's actual wording, per bucket:
	//   ally "regards you as an ally", warmly "looks upon you warmly",
	//   kindly "kindly considers you", amiable "judges you amiably",
	//   indifferent "regards you indifferently", apprehensive "looks your
	//   way apprehensively", dubious "glowers at you dubiously",
	//   threatening "glares at you threateningly", scowling "scowls at you,
	//   ready to attack".
	// Multi-word phrases whose first word is the bucket adverb ("kindly
	// considers you") must be listed explicitly, or the lazy name group
	// swallows the adverb and the clause loses its bucket keyword. The
	// remaining alternatives are older guesses kept for safety.
	// Group 2 captures the disposition clause itself (verb phrase + any
	// trailing adverb, e.g. "regards you indifferently" or "regards you as
	// an ally") up to the " -- " flavor-text delimiter or the closing
	// period, so classifyConsiderBucket can classify it. Examples:
	//   "a grimling cadaverist regards you as an ally."
	//   "a gnoll scowls at you, ready to attack -- what would you like your tombstone to say?"
	//   "Tiam Khonsir glowers at you dubiously -- what would you like your tombstone to say?"
	reConsider = regexp.MustCompile(`^(.+?) ((?:scowls at you|glares at you|glowers at you|looks at you|looks your way|looks upon you|judges you|warmly regards you|kindly regards you|kindly considers you|regards you|considers you)[^-]*?)\s*(?:--.*)?\.?$`)

	// Combat — dodge/parry/riposte/block by player:
	// "You dodge a gnoll's attack!"
	// "You parry a gnoll's attack!"
	// "You riposte a gnoll's attack!"
	// "You block a gnoll's attack!"
	reYouDefend = regexp.MustCompile(`^You (dodge|parry|riposte|block) (.+?)(?:'s)? attack!$`)

	// Death: "You have been slain by a gnoll!" (the client's string 12107
	// ends in "!"; older logs and some tools write a trailing ".").
	reDeath = regexp.MustCompile(`^You have been slain by (.+?)[.!]$`)

	// Death (no killer): "You died."
	reDiedSimple = regexp.MustCompile(`^You died\.$`)

	// Kill — player slays mob: "You have slain a gnoll!"
	reYouKill = regexp.MustCompile(`^You have slain (.+)!$`)

	// Kill — group member slays mob (active form, e.g. some clients):
	// "Playerone has slain a gnoll!"
	reSomeoneSlay = regexp.MustCompile(`^(\w+) has slain (.+)!$`)

	// Kill — passive form used by Project Quarm / EQMac and many EMU servers
	// for third-party kills the player witnesses:
	// "a lightcrawler has been slain by Ineka!"
	// "Zun Thall Xakra has been slain by Stonae!"
	// Target may be multi-word (NPC) or single-word (player); killer can be a
	// possessive pet name ("Gygr`s warder"), so the killer capture is also
	// loose.
	//
	// Note: the bare "X dies." form looks like a kill but is actually
	// Feign Death's cast_on_other text — left for the spell-landed pipeline
	// to classify (and it produces no timer because FD's duration is zero).
	reSlainByPassive = regexp.MustCompile(`^(.+) has been slain by (.+)!$`)

	// Kill — death with no attributed killer, e.g. a mob finished off by a
	// damage-over-time tick while swarming (no melee killing blow). Project
	// Quarm emits the bare past-tense form:
	// "a gnoll died."
	// and some clients/contexts the "has" variant:
	// "a gnoll has died."
	// Both are accepted ("has" optional).
	//
	// Distinct from Feign Death's cast_on_other text, which is "X dies."
	// (present tense, not "died"). No spell in quarm.db uses the "died."
	// phrasing, so this is always a real NPC death and is safe to treat as a
	// kill. The one collision is the player's own "You died." — handled by
	// reDiedSimple instead and guarded out at the call site.
	reNpcDied = regexp.MustCompile(`^(.+?) (?:has )?died\.$`)

	// Heals — player heals a target:
	// "You healed Playerone for 150 hit points."
	// "You healed yourself for 150 hit points."
	reYouHeal = regexp.MustCompile(`^You healed (.+?) for (\d+) hit points?\.$`)

	// Heals — someone heals the player:
	// "Playerone healed you for 150 hit points."
	reHealedYou = regexp.MustCompile(`^(.+?) healed [Yy][Oo][Uu] for (\d+) hit points?\.$`)

	// Heals — third-party: another entity heals someone else.
	// "Playerone healed Playertwo for 150 hit points."
	// Checked after reYouHeal and reHealedYou so those take priority.
	reThirdPartyHeal = regexp.MustCompile(`^(\w+) healed (.+?) for (\d+) hit points?\.$`)

	// Pet owner binding — emitted by EQ when a charm spell takes hold:
	// "Kebartik says 'My leader is Kildrey.'"
	// Pet name allows possessive backtick (e.g. "Grimrose`s warder") and
	// other words; owner is a single player name.
	rePetOwner = regexp.MustCompile(`^(.+?) says '?My leader is (\w+)\.'?$`)

	// Successful-taunt emote — a public NPC "say" naming the taunter, broadcast
	// to everyone in range. Sent by EQMacEmu Mob::Taunt on a SUCCESSFUL
	// single-target taunt when the NPC CanTalk():
	//   "a sand giant says 'I'll teach you to interfere with me Borg.'"
	// The taunter (m[2]) is the player's clean name; m[1] is the mob. Lets the
	// raid threat estimator model taunt (sets the taunter to top-of-list + 10).
	reTaunt = regexp.MustCompile(`^(.+?) says,? '?I'll teach you to interfere with me (.+?)\.'?$`)

	// Generic "<Name> says, '<text>'" line — an NPC's spoken quest-hail or
	// turn-in response. Matched after the more specific say-line patterns
	// above (pet owner, taunt) so those still win. Group 2 is greedy so it
	// captures through the line's true closing quote even when the spoken
	// text itself contains an apostrophe (e.g. a contraction). Requires the
	// third-person "says" conjugation, which excludes the player's own
	// "You say, '...'" (/say uses "say", not "says").
	//   "LuSun says 'Greetings Feane nice to see you.'"
	//   "Herald Telcha says, 'Green Goblin Skin! You have indeed been busy!...'"
	reNPCDialogue = regexp.MustCompile(`^(.+?) says,? '(.+)'$`)

	// Illusion buff dropped — two distinct EQ messages, neither names the
	// race so we treat both as "all illusions on the active player ended":
	//   "Your illusion fades."
	//   "You forget Illusion: <Race>."
	reIllusionFadeNatural = regexp.MustCompile(`^Your illusion fades\.$`)
	reIllusionForget      = regexp.MustCompile(`^You forget Illusion: .+\.$`)

	// Faction standing change — fired once per affected faction, same
	// timestamp as the triggering kill/quest-turn-in/hail. Carries no
	// numeric magnitude, only direction:
	//   "Your faction standing with Guards of Qeynos got worse."
	//   "Your faction standing with Bloodsabers got better."
	reFactionChanged = regexp.MustCompile(`^Your faction standing with (.+) got (better|worse)\.$`)
	// The capped form (client strings 469/471): the change was clamped to
	// nothing because personal faction already sits at the faction's
	// min_cap/max_cap (Client::UpdatePersonalFaction). The one exact
	// faction value EQ ever reveals.
	//   "Your faction standing with Claws of Veeshan could not possibly get any worse."
	reFactionCapped = regexp.MustCompile(`^Your faction standing with (.+) could not possibly get any (better|worse)\.$`)

	// /random dice roll — EQ logs the result as two consecutive lines, each
	// prefixed with `**`:
	//   "**A Magic Die is rolled by Tabbie."
	//   "**It could have been any number from 0 to 222, but this time it
	//    turned up a 69."
	// The first line names the roller; the second carries the range and the
	// resulting value. Consumers pair them by timestamp ordering — see
	// rolltracker for the correlation.
	reRollAnnounce = regexp.MustCompile(`^\*\*A Magic Die is rolled by (.+?)\.$`)
	reRollResult   = regexp.MustCompile(`^\*\*It could have been any number from (\d+) to (\d+), but this time it turned up a (\d+)\.$`)
	// Zeal's abbreviated chat (logged when set to 2) folds both lines into
	// one: "[1-100]: 57 rolled by Bob."
	reRollAbbrev = regexp.MustCompile(`^\[(\d+)-(\d+)\]: (\d+) rolled by (.+?)\.$`)

	// /who rows — EQ writes one per row, two main shapes:
	//
	//   "[60 Necromancer] Foo (Iksar) <Some Guild>"   (named, has race + guild)
	//   "[60 Druid] Bar LFG"                          (named, no race/guild, has flag)
	//   "[ANONYMOUS] Baz"                             (fully anonymous)
	//   "[ANON] Qux"                                  (older client shorthand)
	//
	// Race appears in parentheses, guild in angle brackets. AFK / LFG / LFM
	// flags can appear before or after the race/guild — we collect them by
	// substring match on the trailing text rather than nailing exact order.
	//
	// The class string can contain a single space (e.g. "Shadow Knight"), so
	// the class group is greedy up to the closing bracket.
	reWhoNamed   = regexp.MustCompile(`^\[(\d+)\s+([A-Za-z][A-Za-z ]*?)\]\s+(\w+)(.*)$`)
	reWhoAnon    = regexp.MustCompile(`^\[ANON(?:YMOUS)?\]\s+(\w+)(.*)$`)
	reWhoRace    = regexp.MustCompile(`\(([^)]+)\)`)
	reWhoGuild   = regexp.MustCompile(`<([^>]+)>`)
	reWhoSummary = regexp.MustCompile(`^There (?:are|is) \d+ players? in (.+)\.$`)
	reGuildStat  = regexp.MustCompile(`^(\w+) is a member of (.+)\.$`)

	// Skill improvement: "You have become better at 1H Blunt! (6)". The skill
	// name can contain spaces (e.g. "Dual Wield", "Sense Heading"); the value
	// is the new skill rank.
	reSkillUp = regexp.MustCompile(`^You have become better at (.+)! \((\d+)\)$`)

	// Level change, from eqstr_en.txt strings 447/448/442. The single- and
	// multi-level gain forms are tried before the loss form since a gain is
	// the overwhelmingly common case.
	reLevelGain      = regexp.MustCompile(`^You have gained a level! Welcome to level (\d+)!$`)
	reLevelGainMulti = regexp.MustCompile(`^You have gained (\d+) levels! Welcome to level (\d+)!$`)
	reLevelLoss      = regexp.MustCompile(`^You LOST a level! You are now level (\d+)!$`)

	// AA point gain, from eqstr_en.txt string 446. Note the double space
	// after the first "!" — that's in the client string, not a typo here.
	// Points is the unspent pool. The trailing pluralization varies by
	// client: TAKP resolves the %2 token to "" / "s" ("1 ability point.",
	// "5 ability points."), but the Project Quarm client leaves it literal
	// as "(s)" for the plural case ("5 ability point(s)."), so all three
	// endings are accepted. Missing the "(s)" form silently drops every AA
	// ding whose resulting pool is >1 on Quarm.
	reAAGain = regexp.MustCompile(`^You have gained an ability point!  You now have (\d+) ability point(?:s|\(s\))?\.$`)

	// Spell scribed into the spellbook, from eqstr_en.txt string 12006.
	reSpellScribed = regexp.MustCompile(`^You have finished scribing (.+)\.$`)
)

// ParseRawLine extracts the timestamp and message from any valid EQ log line
// without classifying it as a specific event type. Use this when you need to
// process every log line (e.g. custom trigger matching) regardless of whether
// the line matches a known event pattern.
// Returns (timestamp, message, true) on success, or zero values and false if
// the line does not start with a valid EQ timestamp.
func ParseRawLine(line string) (time.Time, string, bool) {
	if len(line) < tsLen+1 || line[0] != '[' {
		return time.Time{}, "", false
	}
	ts, err := time.ParseInLocation(tsLayout, line[:tsLen], time.Local)
	if err != nil {
		return time.Time{}, "", false
	}
	return ts, line[tsLen+1:], true
}

// ParseLine parses a single raw line from an EQ log file into a LogEvent.
// Returns (event, true) on success, or (zero, false) if the line is not a
// recognised EQ log format or does not match any known event pattern.
func ParseLine(line string) (LogEvent, bool) {
	if len(line) < tsLen+1 || line[0] != '[' {
		return LogEvent{}, false
	}

	tsStr := line[:tsLen]
	ts, err := time.ParseInLocation(tsLayout, tsStr, time.Local)
	if err != nil {
		return LogEvent{}, false
	}

	message := line[tsLen+1:] // skip the trailing space after the timestamp

	ev, ok := classifyMessage(message)
	if !ok {
		return LogEvent{}, false
	}

	ev.Timestamp = ts
	ev.Message = message
	return ev, true
}

// ClassifyMessage reports whether a timestamp-stripped log message matches any
// known event pattern. It is the same classification ParseLine performs (which
// is just this plus stamping the timestamp), exposed so the live-feed raw
// passthrough can tell classified lines from unrecognised chat/system lines
// without re-parsing the full line.
func ClassifyMessage(msg string) (LogEvent, bool) {
	return classifyMessage(msg)
}

// classifyMessage matches a bare log message (timestamp stripped) to a known
// event type and returns a partially-filled LogEvent (no Timestamp/Message yet).
func classifyMessage(msg string) (LogEvent, bool) {
	// --- Zone change ---
	if m := reZone.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventZone,
			Data: ZoneData{ZoneName: m[1]},
		}, true
	}

	// --- Spell begin casting ---
	if m := reSpellCast.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventSpellCast,
			Data: SpellCastData{SpellName: m[1]},
		}, true
	}

	// --- Spell interrupted ---
	if m := reSpellInterruptNamed.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventSpellInterrupt,
			Data: SpellInterruptData{SpellName: m[1]},
		}, true
	}
	if reSpellInterruptGeneric.MatchString(msg) {
		return LogEvent{
			Type: EventSpellInterrupt,
			Data: SpellInterruptData{},
		}, true
	}

	// --- Spell resist ---
	if m := reSpellResist.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventSpellResist,
			Data: SpellResistData{SpellName: m[1]},
		}, true
	}

	// --- Charm-broken (must beat generic spell fade) ---
	// "Your charm spell has worn off." would otherwise classify as a
	// generic spell-fade event with SpellName="charm", which is wrong:
	// charm has special tracker semantics (clears the pet binding).
	if reCharmBroken.MatchString(msg) {
		return LogEvent{
			Type: EventCharmBroken,
			Data: nil,
		}, true
	}

	// "You feign death." — a successful monk/SK feign wipes hate. Matched
	// before the generic spell-fade pass so it gets its own event type.
	if reFeignDeath.MatchString(msg) {
		return LogEvent{
			Type: EventFeignDeath,
			Data: nil,
		}, true
	}

	// "You duck away from the main combat." — a successful Rogue Evade.
	if reRogueEvade.MatchString(msg) {
		return LogEvent{
			Type: EventRogueEvade,
			Data: RogueEvadeData{},
		}, true
	}

	// --- Spell fade ---
	if m := reSpellFade.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventSpellFade,
			Data: SpellFadeData{SpellName: m[1]},
		}, true
	}

	// --- Spell fade from target ---
	if m := reSpellFadeFrom.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventSpellFadeFrom,
			Data: SpellFadeFromData{SpellName: m[1], TargetName: m[2]},
		}, true
	}

	// --- Spell did not take hold ---
	if reSpellDidNotTakeHold.MatchString(msg) {
		return LogEvent{
			Type: EventSpellDidNotTakeHold,
			Data: SpellDidNotTakeHoldData{},
		}, true
	}

	// --- /random dice roll (two-line pair) ---
	// Match before generic combat / cast-index patterns so the "**" prefixed
	// lines can't be misclassified.
	if m := reRollAnnounce.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventRollAnnounce,
			Data: RollAnnounceData{Roller: m[1]},
		}, true
	}
	if m := reRollResult.FindStringSubmatch(msg); m != nil {
		min, _ := strconv.Atoi(m[1])
		max, _ := strconv.Atoi(m[2])
		val, _ := strconv.Atoi(m[3])
		return LogEvent{
			Type: EventRollResult,
			Data: RollResultData{Min: min, Max: max, Value: val},
		}, true
	}
	if m := reRollAbbrev.FindStringSubmatch(msg); m != nil {
		min, _ := strconv.Atoi(m[1])
		max, _ := strconv.Atoi(m[2])
		val, _ := strconv.Atoi(m[3])
		return LogEvent{
			Type: EventRollResult,
			Data: RollResultData{Min: min, Max: max, Value: val, Roller: m[4]},
		}, true
	}

	// --- Illusion buff fade ---
	// Matched before generic combat / cast-index patterns so the very short
	// "Your illusion fades." line can't be misclassified as something else.
	if reIllusionFadeNatural.MatchString(msg) || reIllusionForget.MatchString(msg) {
		return LogEvent{
			Type: EventIllusionFade,
			Data: IllusionFadeData{},
		}, true
	}

	// --- Player hits NPC ---
	if m := reYouHit.FindStringSubmatch(msg); m != nil {
		// Guard: auxiliary verbs ("have", "are", "were", etc.) indicate passive
		// constructions like "You have been healed for X points of damage." that
		// are not combat hits. Only real attack verbs (slash, kick, bash…) pass.
		verb := strings.ToLower(m[1])
		if verb != "have" && verb != "are" && verb != "were" && verb != "been" && verb != "is" {
			dmg, _ := strconv.Atoi(m[3])
			return LogEvent{
				Type: EventCombatHit,
				Data: CombatHitData{
					Actor:  "You",
					Skill:  m[1],
					Target: m[2],
					Damage: dmg,
				},
			}, true
		}
	}

	// --- Player's spell hits target (passive non-melee form) ---
	if m := reTargetHitNonMelee.FindStringSubmatch(msg); m != nil {
		dmg, _ := strconv.Atoi(m[2])
		return LogEvent{
			Type: EventCombatHit,
			Data: CombatHitData{
				Actor:  "You",
				Skill:  "spell",
				Target: m[1],
				Damage: dmg,
			},
		}, true
	}

	// --- Damage-shield flavor line ---
	// Always immediately follows the non-melee hit line it retracts hate for
	// (own or another actor's), so it's checked early alongside the other
	// non-melee forms.
	if m := reDamageShieldFlavor.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventDamageShield,
			Data: DamageShieldData{Target: m[1]},
		}, true
	}

	// --- DoT tick (player's own DoT) ---
	// Tried before reNonMeleeHit so the "from your <Spell>" form isn't
	// considered as a candidate for that pattern.
	if m := reDoTTickFromYou.FindStringSubmatch(msg); m != nil {
		dmg, _ := strconv.Atoi(m[2])
		return LogEvent{
			Type: EventCombatHit,
			Data: CombatHitData{
				Actor:     "You",
				Skill:     "dot",
				Target:    m[1],
				Damage:    dmg,
				SpellName: m[3],
			},
		}, true
	}

	// --- Critical hit announcement (PQ / EQMac standalone form) ---
	// Emitted before the matching damage line; we surface it as its own event
	// so the tracker can correlate with the next CombatHit from this actor.
	if m := reCritHit.FindStringSubmatch(msg); m != nil {
		dmg, _ := strconv.Atoi(m[2])
		return LogEvent{
			Type: EventCritHit,
			Data: CritHitData{Actor: m[1], Damage: dmg},
		}, true
	}

	// --- Critical spell hit announcement (self form) ---
	if m := reCritBlastSelf.FindStringSubmatch(msg); m != nil {
		dmg, _ := strconv.Atoi(m[1])
		return LogEvent{
			Type: EventCritHit,
			Data: CritHitData{Actor: "You", Damage: dmg},
		}, true
	}

	// --- Critical spell hit announcement (other actors) ---
	if m := reCritBlast.FindStringSubmatch(msg); m != nil {
		dmg, _ := strconv.Atoi(m[2])
		return LogEvent{
			Type: EventCritHit,
			Data: CritHitData{Actor: m[1], Damage: dmg},
		}, true
	}

	// --- Charmed pet attack tell ---
	// Tried before the generic "X tells you, '…'" verified-player pattern so
	// the more specific charmed-pet form wins on overlapping matches.
	if m := reCharmedPetTell.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventCharmedPet,
			Data: CharmedPetData{Pet: m[1]},
		}, true
	}

	// --- Verified-player chat line ---
	// Comes before the generic spell-landed fallback so chat lines never get
	// mis-classified as spell text. Captures only the speaker name; the
	// channel and message body are intentionally discarded — we only need to
	// learn that this name is a player.
	if m := reVerifiedPlayerTell.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventVerifiedPlayer,
			Data: VerifiedPlayerData{Name: m[1]},
		}, true
	}

	// --- Named entity hits another with non-melee (spell damage) ---
	if m := reNonMeleeHit.FindStringSubmatch(msg); m != nil {
		actor := m[1]
		target := m[2]
		dmg, _ := strconv.Atoi(m[3])
		if strings.EqualFold(target, "you") {
			target = "You"
		}
		return LogEvent{
			Type: EventCombatHit,
			Data: CombatHitData{
				Actor:  actor,
				Skill:  "spell",
				Target: target,
				Damage: dmg,
			},
		}, true
	}

	// --- NPC hits player ---
	if m := reNPCHitYou.FindStringSubmatch(msg); m != nil {
		dmg, _ := strconv.Atoi(m[2])
		skill := extractVerb(msg, m[1])
		return LogEvent{
			Type: EventCombatHit,
			Data: CombatHitData{
				Actor:  m[1],
				Skill:  skill,
				Target: "You",
				Damage: dmg,
			},
		}, true
	}

	// --- Player misses NPC ---
	if m := reYouMiss.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventCombatMiss,
			Data: CombatMissData{
				Actor:    "You",
				Target:   m[2],
				MissType: "miss",
			},
		}, true
	}

	// --- NPC misses player ---
	if m := reNPCMissYou.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventCombatMiss,
			Data: CombatMissData{
				Actor:    m[1],
				Target:   "You",
				MissType: "miss",
			},
		}, true
	}

	// --- Player dodges/parries/ripostes/blocks ---
	if m := reYouDefend.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventCombatMiss,
			Data: CombatMissData{
				Actor:    m[2],
				Target:   "You",
				MissType: m[1],
			},
		}, true
	}

	// --- Third-party hit (other players hitting NPCs, etc.) ---
	// Checked after all player/NPC-specific patterns to avoid false matches.
	if m := reThirdPartyHit.FindStringSubmatch(msg); m != nil {
		// Guard: skip if actor is "You" (reYouHit already handled it), if the
		// target contains "you" (reNPCHitYou already handled it), or if the
		// actor is a bare article ("a", "an", "the") — this means the regex
		// captured only the first word of a multi-word NPC name.
		if m[1] != "You" && !strings.EqualFold(m[3], "you") && !isArticle(m[1]) {
			dmg, _ := strconv.Atoi(m[4])
			return LogEvent{
				Type: EventCombatHit,
				Data: CombatHitData{
					Actor:  m[1],
					Skill:  m[2],
					Target: m[3],
					Damage: dmg,
				},
			}, true
		}
	}

	// --- Player heals a target ---
	if m := reYouHeal.FindStringSubmatch(msg); m != nil {
		amt, _ := strconv.Atoi(m[2])
		target := m[1]
		if strings.EqualFold(target, "yourself") {
			target = "You"
		}
		return LogEvent{
			Type: EventHeal,
			Data: HealData{Actor: "You", Target: target, Amount: amt},
		}, true
	}

	// --- Someone heals the player ---
	if m := reHealedYou.FindStringSubmatch(msg); m != nil {
		amt, _ := strconv.Atoi(m[2])
		return LogEvent{
			Type: EventHeal,
			Data: HealData{Actor: m[1], Target: "You", Amount: amt},
		}, true
	}

	// --- Third-party heal ---
	if m := reThirdPartyHeal.FindStringSubmatch(msg); m != nil {
		if m[1] != "You" && !strings.EqualFold(m[2], "you") {
			amt, _ := strconv.Atoi(m[3])
			return LogEvent{
				Type: EventHeal,
				Data: HealData{Actor: m[1], Target: m[2], Amount: amt},
			}, true
		}
	}

	// --- Player slays mob ---
	if m := reYouKill.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventKill,
			Data: KillData{Killer: "You", Target: m[1]},
		}, true
	}

	// --- Group member slays mob (active form) ---
	if m := reSomeoneSlay.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventKill,
			Data: KillData{Killer: m[1], Target: m[2]},
		}, true
	}

	// --- Passive-form kill ("X has been slain by Y!") ---
	// Project Quarm / EQMac use this for every third-party kill the player
	// witnesses. Without this branch, raid-target deaths never produce
	// EventKill so the combat tracker's active fight is left alive until
	// the inactivity timeout — which is rare in practice because heals and
	// re-engages keep extending it.
	if m := reSlainByPassive.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventKill,
			Data: KillData{Killer: m[2], Target: m[1]},
		}, true
	}

	// --- Kill with no attributed killer ("X died." / "X has died.") ---
	// DoT/swarm kills where the player lands no melee killing blow produce
	// this form instead of "You have slain X!". Without it, swarmed mobs
	// never emit EventKill, so respawn timers never start. Killer is left
	// empty — every EventKill consumer keys off Target only.
	//
	// Skip the player's own "You died." — that's a death, not a kill, and is
	// classified by reDiedSimple just below.
	if m := reNpcDied.FindStringSubmatch(msg); m != nil && m[1] != "You" {
		return LogEvent{
			Type: EventKill,
			Data: KillData{Killer: "", Target: m[1]},
		}, true
	}

	// --- Death ---
	if m := reDeath.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventDeath,
			Data: DeathData{SlainBy: m[1]},
		}, true
	}
	if reDiedSimple.MatchString(msg) {
		return LogEvent{
			Type: EventDeath,
			Data: DeathData{},
		}, true
	}

	// --- Faction standing change ---
	if m := reFactionChanged.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventFactionChanged,
			Data: FactionChangedData{Faction: m[1], Direction: m[2]},
		}, true
	}
	if m := reFactionCapped.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventFactionChanged,
			Data: FactionChangedData{Faction: m[1], Direction: m[2], AtCap: true},
		}, true
	}

	// --- Pet owner binding ---
	// Matched before /con because both consume "<name> says ..." style lines.
	if m := rePetOwner.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventPetOwner,
			Data: PetOwnerData{Pet: m[1], Owner: m[2]},
		}, true
	}

	// --- Successful taunt emote ---
	// Also a "<name> says ..." line; matched before /con for the same reason.
	if m := reTaunt.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventTaunt,
			Data: TauntData{Mob: m[1], Taunter: m[2]},
		}, true
	}

	// --- Generic NPC dialogue (quest hail/turn-in flavor text) ---
	// Tried after the specific say-line patterns (pet owner, taunt) so those
	// take priority on overlapping matches; tried before /con since neither
	// overlaps in practice (disposition clauses never use "says").
	if m := reNPCDialogue.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventNPCDialogue,
			Data: NPCDialogueData{NPCName: m[1], Text: m[2]},
		}, true
	}

	// --- /con result ---
	if m := reConsider.FindStringSubmatch(msg); m != nil {
		// NPC names never start with "You" — guard against player-action lines
		// (e.g. "You have entered …") that the regex could otherwise match if
		// they contain a disposition phrase elsewhere in the text.
		if !strings.HasPrefix(m[1], "You") {
			disposition := strings.TrimSpace(m[2])
			return LogEvent{
				Type: EventConsidered,
				Data: ConsideredData{
					TargetName:  m[1],
					Disposition: disposition,
					Bucket:      classifyConsiderBucket(disposition),
				},
			}, true
		}
	}

	// --- /who row ---
	// Tried before spell-landed because some spell cast_on_other strings
	// could conceivably collide with our generic name-capturing patterns.
	// Both forms emit EventWhoEntry — anonymous and named.
	if data, ok := parseWhoLine(msg); ok {
		return LogEvent{
			Type: EventWhoEntry,
			Data: data,
		}, true
	}

	// --- /who summary ---
	// Trailing line of every /who block: "There are N players in <Zone>."
	// Authoritative zone source for the entries that just came through;
	// consumers buffer EventWhoEntry rows and flush on EventWhoSummary.
	if m := reWhoSummary.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventWhoSummary,
			Data: WhoSummaryData{Zone: strings.TrimSpace(m[1])},
		}, true
	}

	// --- /guildstat reply ---
	// Single chat-line reply when the player runs /guildstat on a target:
	// "<Player> is a member of <Guild>." Feeds the player tracker so
	// guild affiliation can be captured without a /who that shows it.
	if m := reGuildStat.FindStringSubmatch(msg); m != nil {
		return LogEvent{
			Type: EventGuildStat,
			Data: GuildStatData{
				Player: m[1],
				Guild:  strings.TrimSpace(m[2]),
			},
		}, true
	}

	// Level gain/loss — feeds the per-character Progression Recap.
	if m := reLevelGain.FindStringSubmatch(msg); m != nil {
		lvl, _ := strconv.Atoi(m[1])
		return LogEvent{Type: EventLevelChange, Data: LevelChangeData{Level: lvl, Delta: 1}}, true
	}
	if m := reLevelGainMulti.FindStringSubmatch(msg); m != nil {
		delta, _ := strconv.Atoi(m[1])
		lvl, _ := strconv.Atoi(m[2])
		return LogEvent{Type: EventLevelChange, Data: LevelChangeData{Level: lvl, Delta: delta}}, true
	}
	if m := reLevelLoss.FindStringSubmatch(msg); m != nil {
		lvl, _ := strconv.Atoi(m[1])
		return LogEvent{Type: EventLevelChange, Data: LevelChangeData{Level: lvl, Delta: -1}}, true
	}

	// AA point gain — feeds the per-character Progression Recap.
	if m := reAAGain.FindStringSubmatch(msg); m != nil {
		pts, _ := strconv.Atoi(m[1])
		return LogEvent{Type: EventAAGain, Data: AAGainData{Points: pts}}, true
	}

	// Spell scribed into the spellbook — feeds the per-character Progression
	// Recap. Tried before the spell-landed fallback below, whose patterns
	// are keyed off entirely different phrasing but are matched last as a
	// catch-all.
	if m := reSpellScribed.FindStringSubmatch(msg); m != nil {
		return LogEvent{Type: EventSpellScribed, Data: SpellScribedData{SpellName: strings.TrimSpace(m[1])}}, true
	}

	// "You have become better at <Skill>! (<rank>)" — a skill gain for the
	// active character. Feeds the per-character Skill Tracker.
	if m := reSkillUp.FindStringSubmatch(msg); m != nil {
		rank, _ := strconv.Atoi(m[2])
		return LogEvent{
			Type: EventSkillUp,
			Data: SkillUpData{
				SkillName: strings.TrimSpace(m[1]),
				Rank:      rank,
			},
		}, true
	}

	// --- Spell landed (cast_on_you / cast_on_other) ---
	// Tried last so structured event patterns take priority; this avoids
	// misclassifying combat/heal/zone lines whose phrasing might happen to
	// resemble a spell's flavor text.
	if idx := activeCastIndex.Load(); idx != nil {
		if cm := idx.Match(msg); cm != nil {
			return LogEvent{
				Type: EventSpellLanded,
				Data: spellLandedData(cm),
			}, true
		}
	}

	return LogEvent{}, false
}

// parseWhoLine matches a /who output row in either anonymous or named form.
// Returns the populated WhoEntryData (without Zone — the caller supplies that
// from out-of-band state) and true on success, zero value and false otherwise.
func parseWhoLine(msg string) (WhoEntryData, bool) {
	if m := reWhoAnon.FindStringSubmatch(msg); m != nil {
		name := m[1]
		trailing := m[2]
		return WhoEntryData{
			Name:      name,
			Anonymous: true,
			LFG:       strings.Contains(trailing, " LFG"),
			AFK:       strings.Contains(trailing, " AFK"),
		}, true
	}
	if m := reWhoNamed.FindStringSubmatch(msg); m != nil {
		levelStr := m[1]
		class := strings.TrimSpace(m[2])
		name := m[3]
		trailing := m[4]
		level, err := strconv.Atoi(levelStr)
		if err != nil {
			return WhoEntryData{}, false
		}
		data := WhoEntryData{
			Name:  name,
			Level: level,
			Class: class,
			LFG:   strings.Contains(trailing, " LFG"),
			AFK:   strings.Contains(trailing, " AFK"),
		}
		if rm := reWhoRace.FindStringSubmatch(trailing); rm != nil {
			data.Race = strings.TrimSpace(rm[1])
		}
		if gm := reWhoGuild.FindStringSubmatch(trailing); gm != nil {
			data.Guild = strings.TrimSpace(gm[1])
		}
		return data, true
	}
	return WhoEntryData{}, false
}

// spellLandedData converts a CastMatch into the JSON payload emitted on the
// wire. Candidates is populated only for ambiguous matches so the typical
// (unique-text) case stays compact.
func spellLandedData(cm *CastMatch) SpellLandedData {
	d := SpellLandedData{
		SpellID:    cm.SpellID,
		SpellName:  cm.SpellName,
		TargetName: cm.TargetName,
	}
	switch cm.Kind {
	case MatchSelf:
		d.Kind = SpellLandedKindYou
	case MatchOther:
		d.Kind = SpellLandedKindOther
	}
	if cm.SpellID == 0 && len(cm.Candidates) > 1 {
		d.Candidates = make([]SpellLandedCandidate, 0, len(cm.Candidates))
		for _, c := range cm.Candidates {
			d.Candidates = append(d.Candidates, SpellLandedCandidate{
				SpellID:   c.SpellID,
				SpellName: c.SpellName,
			})
		}
	}
	return d
}

// extractVerb attempts to pull the conjugated attack verb out of an NPC hit
// message. The actor name is known, so the verb immediately follows it.
// e.g. "A gnoll slashes you for 50 points of damage." → "slashes"
// Returns an empty string if the verb cannot be extracted.
func extractVerb(msg, actor string) string {
	rest := strings.TrimPrefix(msg, actor+" ")
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// isArticle reports whether word is a bare English article (a, an, the).
// Used to prevent the third-party hit regex from misparsing multi-word NPC
// names where only the leading article is captured as the actor.
func isArticle(word string) bool {
	switch strings.ToLower(word) {
	case "a", "an", "the":
		return true
	}
	return false
}

// CanonicalNPCName normalises the casing of a leading English indefinite
// article so the same mob keys identically regardless of where it appears in a
// log line. EQ is inconsistent about this: a combat line capitalises the
// article when the mob is the subject ("A wolf bites YOU"), an object-position
// capture keeps it lowercase ("you slash a wolf"), and say-emotes are mixed
// ("a fetid fiend says ..." but also "A shadow reaver says ..."). The Zeal pipe
// and /pet leader report a clean lowercase spawn name. Any structure keyed by
// these raw names with an exact, case-sensitive match (combat pet owners,
// threat per-mob hate, raidthreat taunt offsets and target highlight) splits
// the same mob across two keys when the casing differs. Folding the leading
// "A "/"An " to lowercase at every name-ingest point keeps the key stable.
// Unique "The <Name>" mobs are left untouched — EQ keeps their article
// capitalised in every position — and real player names are single tokens with
// no space, so they never match.
func CanonicalNPCName(name string) string {
	switch {
	case strings.HasPrefix(name, "A "):
		return "a " + name[len("A "):]
	case strings.HasPrefix(name, "An "):
		return "an " + name[len("An "):]
	default:
		return name
	}
}

// MatchNPCNameCase returns the spelling of name that known already holds when
// the two differ only in the case of the first letter, else name unchanged.
// Article-less NPCs ("froglok krup shaman") are logged lowercase mid-sentence
// but capitalised when they open the line ("Froglok krup shaman hits YOU"),
// and CanonicalNPCName can't fold that without context: a lowercase first
// letter is only right for those NPCs, never for "Lord Nagafen" or a player.
// Matching against the keys a caller is already tracking keeps one mob on one
// key whichever spelling arrived first. known is called at most twice.
func MatchNPCNameCase(name string, known func(string) bool) string {
	if name == "" || known(name) {
		return name
	}
	r, size := utf8.DecodeRuneInString(name)
	var alt string
	switch {
	case unicode.IsUpper(r):
		alt = string(unicode.ToLower(r)) + name[size:]
	case unicode.IsLower(r):
		alt = string(unicode.ToUpper(r)) + name[size:]
	default:
		return name
	}
	if known(alt) {
		return alt
	}
	return name
}

// classifyConsiderBucket maps a /con disposition clause (reConsider's group 2)
// to one of the nine classic EQ faction buckets via keyword match,
// best-effort. Confirmed against real Project Quarm session logs: scowling,
// threatening, dubious, apprehensive, indifferent, amiable, warmly. Kindly
// and ally follow standard EQ classic wording but haven't been observed in a
// captured log line yet. Returns "" when the clause matches no known keyword.
func classifyConsiderBucket(clause string) FactionBucket {
	low := strings.ToLower(clause)
	switch {
	case strings.Contains(low, "as an ally"):
		return BucketAlly
	case strings.Contains(low, "warmly"):
		return BucketWarmly
	case strings.Contains(low, "kindly"):
		return BucketKindly
	case strings.Contains(low, "amiabl"):
		return BucketAmiable
	case strings.Contains(low, "indifferent"):
		return BucketIndifferent
	case strings.Contains(low, "apprehens"):
		return BucketApprehensive
	case strings.Contains(low, "dubious"):
		return BucketDubious
	case strings.Contains(low, "threaten"):
		return BucketThreatening
	case strings.Contains(low, "scowl"):
		return BucketScowling
	default:
		return ""
	}
}
