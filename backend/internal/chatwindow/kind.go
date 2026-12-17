package chatwindow

import (
	"regexp"
	"strings"
	"sync"

	"github.com/jasonsoprovich/pq-companion/backend/internal/logparser"
)

// Kinds of non-chat line (Line.Kind). They split "other log lines" so a
// window can take system messages without combat spam.
const (
	KindSystem = "system"
	KindCombat = "combat"
	// KindAlerts is an NPC's rampage, flurry, enrage or frenzy, which the
	// game shows in red: its own kind so a window can take them without
	// the rest of combat.
	KindAlerts = "alerts"
	// KindDoTs is your own DoT ticks ("a gnoll has taken 48 damage from
	// your Asphyxiate."); the client logs nobody else's.
	KindDoTs   = "dots"
	KindSpells = "spells"
	KindLoot   = "loot"
	// KindZeal is Zeal's machine messages sent through raid or group say
	// (nameplate tags, map markers), which Zeal itself can move to its own
	// spam channel.
	KindZeal = "zeal"
	KindMisc = "misc"
)

// Kinds lists every kind in display order.
var Kinds = []string{KindSystem, KindCombat, KindAlerts, KindDoTs, KindSpells, KindLoot, KindZeal, KindMisc}

var knownKinds = map[string]bool{
	KindSystem: true, KindCombat: true, KindAlerts: true, KindDoTs: true, KindSpells: true,
	KindLoot: true, KindZeal: true, KindMisc: true,
}

// Whose a combat, spell or pet-chatter line is (Line.Who), for
// Sources.OtherWho. Lines it can't place carry no Who and are never
// filtered by it.
const (
	WhoYou    = "you"    // by you, on you, or your own spell's landing
	WhoPet    = "pet"    // by or on your pet
	WhoOthers = "others" // anyone else, other players' pets included
)

// Whos lists every Who in display order.
var Whos = []string{WhoYou, WhoPet, WhoOthers}

var knownWhos = map[string]bool{WhoYou: true, WhoPet: true, WhoOthers: true}

// otherKeyPrefix starts a category key ("other:system"). Named channel keys
// are alphanumeric, so the colon can't collide with one.
const otherKeyPrefix = ChannelOther + ":"

// NamedWildcard is the tab source for every named channel.
const NamedWildcard = "named:*"

// OtherKey is the category key for a kind.
func OtherKey(kind string) string { return otherKeyPrefix + kind }

// splitOtherKey returns the kind of a category key ("other:combat" →
// "combat", true); plain "other" → "", true; anything else → "", false.
func splitOtherKey(key string) (string, bool) {
	if key == ChannelOther {
		return "", true
	}
	if k, ok := strings.CutPrefix(key, otherKeyPrefix); ok && knownKinds[k] {
		return k, true
	}
	return "", false
}

var eventKinds = map[logparser.EventType]string{
	logparser.EventZone:           KindSystem,
	logparser.EventWhoEntry:       KindSystem,
	logparser.EventWhoSummary:     KindSystem,
	logparser.EventGuildStat:      KindSystem,
	logparser.EventLevelChange:    KindSystem,
	logparser.EventAAGain:         KindSystem,
	logparser.EventSkillUp:        KindSystem,
	logparser.EventSpellScribed:   KindSystem,
	logparser.EventFactionChanged: KindSystem,

	logparser.EventCombatHit:    KindCombat,
	logparser.EventCombatMiss:   KindCombat,
	logparser.EventCritHit:      KindCombat,
	logparser.EventDeath:        KindCombat,
	logparser.EventKill:         KindCombat,
	logparser.EventDamageShield: KindCombat,
	logparser.EventTaunt:        KindCombat,
	logparser.EventRogueEvade:   KindCombat,
	logparser.EventFeignDeath:   KindCombat,

	logparser.EventSpellCast:           KindSpells,
	logparser.EventSpellInterrupt:      KindSpells,
	logparser.EventSpellResist:         KindSpells,
	logparser.EventSpellFade:           KindSpells,
	logparser.EventSpellFadeFrom:       KindSpells,
	logparser.EventSpellDidNotTakeHold: KindSpells,
	logparser.EventSpellLanded:         KindSpells,
	logparser.EventHeal:                KindSpells,
	logparser.EventIllusionFade:        KindSpells,
	logparser.EventCharmBroken:         KindSpells,
}

const motdPrefix = "MESSAGE OF THE DAY:"

var (
	reLoot  = regexp.MustCompile(`^--.+ ha(?:s|ve) looted .+--$`)
	reMoney = regexp.MustCompile(`^You receive .*\b(?:platinum|gold|silver|copper)\b`)
	// Other players' casts, which the parser leaves alone (it only tracks
	// your own).
	reOtherCast = regexp.MustCompile(`^.+ begins to (?:cast a spell|sing a song)\.$`)
	// Casting chatter the parser has no event for: interrupts and recovered
	// concentration, songs cut off, crit heals, glowing clickies, and the
	// bard blast emote, focus effect emotes. Without these they land in misc and drown it.
	reSpellChatter = regexp.MustCompile(`^(?:.+'s casting is interrupted!` +
		`|.+ regains concentration and continues casting\.` +
		`|You regain your concentration and continue your casting\.` +
		`|.+'s song ends abruptly\.|Your song ends abruptly\.` +
		`|.+ performs? an exceptional heal! \(\d+\)` +
		`|.+ begins to glow\.` +
		// Focus effects firing on your gear.
		`|Your .+ (?:shimmers briefly|flickers with a pale light|sparkles|feels alive with power)\.` +
		`|.+ lets loose a piercing blast\.)$`)
	reExp  = regexp.MustCompile(`^You gain(?:ed)? (?:raid |party |group )?experience`)
	reCamp = regexp.MustCompile(`^It will take (?:you )?about \d+ (?:more )?seconds to prepare your camp\.$`)
	// NPC special attacks, red in the game: "X goes on a RAMPAGE against
	// Y!", "X executes a FLURRY of attacks on Y!", "X has become ENRAGED.",
	// "X goes into a berserker frenzy!", "X is no longer enraged.".
	reNPCAlert = regexp.MustCompile(`^.+ (?:goes on a (?:WILD )?RAMPAGE\b.*!` +
		`|executes a FLURRY of attacks on .+!` +
		`|has become ENRAGED\.|is no longer enraged\.` +
		`|goes into a berserker frenzy!)$`)
	// The client's save notice ("Osui saved.").
	reSaved = regexp.MustCompile(`^[A-Z][a-z]+ saved\.$`)
	// A guild MOTD logs as "Name - text" with no prefix.
	reGuildMOTD = regexp.MustCompile(`^[A-Z][a-z]+ - .+`)
	// Pets talk to their owner and call them Master: "Gobaner says 'Sorry,
	// Master..calming down.'", "Gobaner tells you, 'Attacking a gnoll
	// Master.'". Every pet in range talks, not only yours.
	rePetChatter = regexp.MustCompile(`^(.+?) (?:says '|tells you, ').*\bMaster\b.*'$`)
	// Lines about you: "You slash…", "…hits YOU…", "Your skin…".
	reYouWord = regexp.MustCompile(`\b(?:[Yy]ou|YOU|[Yy]our|YOUR|[Yy]ourself)\b`)
	// Your own spell damage. The client logs only your nukes and DoTs in
	// this passive form; everyone else's read "X hit Y for N points of
	// non-melee damage."
	reMyNonMelee = regexp.MustCompile(`^.+ was hit by non-melee for \d+ points? of damage\.$`)
)

// myCastLandWindowMs is how long after "You begin casting X" a cast_on_other
// landing for X counts as yours. The longest casts are around 10 seconds.
const myCastLandWindowMs = 15_000

// lastCast is the active character's last spell cast.
type lastCast struct {
	spell string // lowercased
	at    int64  // unix ms
}

var systemPrefixes = []string{
	motdPrefix,
	"GUILD MOTD:",
	"Welcome to ",
	"Autojoining channels",
	"Channels: ",
	"[AFK Kick]",
	"You are encumbered",
	"You are no longer encumbered",
	"You abandon your preparations to camp",
	"You are currently bound in",
	"You are not in a guild",
	"Friends currently on EverQuest",
	"Your Location is",
	"LOADING, PLEASE WAIT",
}

// guildMOTDWindowMs is how soon after the server MOTD a "Name - text" line
// must come to count as the guild MOTD.
const guildMOTDWindowMs = 3000

// kindClassifier sorts non-chat lines into kinds. It holds one piece of
// state: when each character last saw the server MOTD, because the guild
// MOTD that follows it has no prefix ("Kess - SHAKE IT OFF"). The first
// line after the MOTD, within guildMOTDWindowMs, shaped like "Name - text"
// is taken as the guild MOTD. That is a guess, not a match: a guild MOTD
// set mid-session lands in misc. Safe for concurrent use.
type kindClassifier struct {
	mu     sync.Mutex
	motdAt map[string]int64 // lowercased character → unix ms
	// cast is each character's last "You begin casting", so a landing
	// that names no caster can still be told apart as yours.
	cast map[string]lastCast
	// petName gives the active character's pet name ("" = none). nil = no
	// pet is ever known.
	petName func() string
	// dots holds the spells each character's DoT ticks have named
	// (character + "\x00" + lowercased spell), so the spell's "has worn
	// off" line files with the ticks.
	dots map[string]bool
	// conOf gives a considered NPC's con color (ConGreen, …; "" = can't
	// tell). nil = never colored.
	conOf func(npc string) string
}

// lineClass is how a non-chat line was classified.
type lineClass struct {
	kind, who string
	con       string // a /con line's con color, when known
}

func newKindClassifier() *kindClassifier {
	return &kindClassifier{motdAt: map[string]int64{}, cast: map[string]lastCast{},
		dots: map[string]bool{}}
}

// reset forgets the MOTD and last-cast state (replay start/stop, character
// change).
func (k *kindClassifier) reset() {
	k.mu.Lock()
	k.motdAt = map[string]int64{}
	k.cast = map[string]lastCast{}
	k.dots = map[string]bool{}
	k.mu.Unlock()
}

func (k *kindClassifier) setPetName(fn func() string) {
	k.mu.Lock()
	k.petName = fn
	k.mu.Unlock()
}

// classify returns the kind of a non-chat line and, for combat, spells and
// pet chatter, whose it is. A nil classifier skips the guild MOTD guess and
// knows no casts or pet.
func (k *kindClassifier) classify(tsMs int64, character, msg string) (kind, who string) {
	c := k.classifyLine(tsMs, character, msg)
	return c.kind, c.who
}

func (k *kindClassifier) setConOf(fn func(npc string) string) {
	k.mu.Lock()
	k.conOf = fn
	k.mu.Unlock()
}

// classifyLine is classify plus a /con line's con color.
func (k *kindClassifier) classifyLine(tsMs int64, character, msg string) lineClass {
	kind, ev := classifyKindEvent(msg)
	if k == nil {
		return lineClass{kind: kind, who: whoOf(kind, msg, ev, "", false)}
	}
	char := strings.ToLower(character)
	k.mu.Lock()
	if ev != nil {
		switch d := ev.Data.(type) {
		case logparser.CombatHitData:
			if kind == KindDoTs {
				k.dots[char+"\x00"+strings.ToLower(d.SpellName)] = true
			}
		case logparser.SpellFadeData:
			if k.dots[char+"\x00"+strings.ToLower(d.SpellName)] {
				kind = KindDoTs
			}
		}
	}
	at, pending := k.motdAt[char]
	delete(k.motdAt, char)
	if strings.HasPrefix(msg, motdPrefix) {
		k.motdAt[char] = tsMs
	}
	if ev != nil && ev.Type == logparser.EventSpellCast {
		if d, ok := ev.Data.(logparser.SpellCastData); ok {
			k.cast[char] = lastCast{spell: strings.ToLower(d.SpellName), at: tsMs}
		}
	}
	mine := false
	if ev != nil && ev.Type == logparser.EventSpellLanded {
		lc, ok := k.cast[char]
		mine = ok && tsMs >= lc.at && tsMs-lc.at <= myCastLandWindowMs && landedIs(ev, lc.spell)
	}
	petName, conOf := k.petName, k.conOf
	k.mu.Unlock()
	if pending && tsMs-at <= guildMOTDWindowMs && tsMs >= at && reGuildMOTD.MatchString(msg) {
		return lineClass{kind: KindSystem}
	}
	pet := ""
	if petName != nil {
		pet = petName()
	}
	c := lineClass{kind: kind, who: whoOf(kind, msg, ev, pet, mine)}
	if ev != nil && ev.Type == logparser.EventConsidered && conOf != nil {
		if d, ok := ev.Data.(logparser.ConsideredData); ok {
			c.con = conOf(d.TargetName)
		}
	}
	return c
}

// landedIs reports whether a spell-landed event could be spell (lowercased).
func landedIs(ev *logparser.LogEvent, spell string) bool {
	d, ok := ev.Data.(logparser.SpellLandedData)
	if !ok || spell == "" {
		return false
	}
	if strings.EqualFold(d.SpellName, spell) {
		return true
	}
	for _, c := range d.Candidates {
		if strings.EqualFold(c.SpellName, spell) {
			return true
		}
	}
	return false
}

// whoOf places a combat, spell or pet-chatter line. mine is true when the
// line is a landing of the spell you just cast.
func whoOf(kind, msg string, ev *logparser.LogEvent, pet string, mine bool) string {
	if m := rePetChatter.FindStringSubmatch(msg); m != nil {
		if pet != "" && strings.EqualFold(m[1], pet) {
			return WhoPet
		}
		return WhoOthers
	}
	if kind == KindDoTs {
		return WhoYou
	}
	if kind != KindCombat && kind != KindSpells {
		return ""
	}
	if ev != nil && ev.Type == logparser.EventSpellLanded {
		if d, ok := ev.Data.(logparser.SpellLandedData); ok && d.Kind == logparser.SpellLandedKindYou {
			return WhoYou
		}
		if mine {
			return WhoYou
		}
	}
	if reMyNonMelee.MatchString(msg) || reYouWord.MatchString(msg) {
		return WhoYou
	}
	if pet != "" && mentions(msg, pet) {
		return WhoPet
	}
	return WhoOthers
}

// mentions reports whether name appears in msg as a whole name (not inside
// a longer word), ignoring case.
func mentions(msg, name string) bool {
	lm, ln := strings.ToLower(msg), strings.ToLower(name)
	for from := 0; ; {
		i := strings.Index(lm[from:], ln)
		if i < 0 {
			return false
		}
		i += from
		end := i + len(ln)
		if (i == 0 || !isNameByte(lm[i-1])) && (end == len(lm) || !isNameByte(lm[end])) {
			return true
		}
		from = i + 1
	}
}

func isNameByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '_'
}

// classifyKind is the stateless part of classify.
func classifyKind(msg string) string {
	kind, _ := classifyKindEvent(msg)
	return kind
}

// classifyKindEvent is classifyKind plus the parser event behind the kind,
// when there is one.
func classifyKindEvent(msg string) (string, *logparser.LogEvent) {
	for _, p := range systemPrefixes {
		if strings.HasPrefix(msg, p) {
			return KindSystem, nil
		}
	}
	if reCamp.MatchString(msg) || reExp.MatchString(msg) || reSaved.MatchString(msg) {
		return KindSystem, nil
	}
	if reLoot.MatchString(msg) || reMoney.MatchString(msg) {
		return KindLoot, nil
	}
	if reOtherCast.MatchString(msg) || reSpellChatter.MatchString(msg) {
		return KindSpells, nil
	}
	if reNPCAlert.MatchString(msg) {
		return KindAlerts, nil
	}
	if ev, ok := logparser.ClassifyMessage(msg); ok {
		if d, ok := ev.Data.(logparser.CombatHitData); ok && d.Skill == "dot" {
			return KindDoTs, &ev
		}
		if kind, ok := eventKinds[ev.Type]; ok {
			return kind, &ev
		}
		if ev.Type == logparser.EventConsidered {
			return KindMisc, &ev
		}
	}
	return KindMisc, nil
}

func (k *kindClassifier) petNameFunc() func() string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.petName
}
