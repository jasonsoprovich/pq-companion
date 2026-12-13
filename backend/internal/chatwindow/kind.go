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
	KindSpells = "spells"
	KindLoot   = "loot"
	KindMisc   = "misc"
)

// Kinds lists every kind in display order.
var Kinds = []string{KindSystem, KindCombat, KindSpells, KindLoot, KindMisc}

var knownKinds = map[string]bool{
	KindSystem: true, KindCombat: true, KindSpells: true, KindLoot: true, KindMisc: true,
}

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
	// bard blast emote. Without these they land in misc and drown it.
	reSpellChatter = regexp.MustCompile(`^(?:.+'s casting is interrupted!` +
		`|.+ regains concentration and continues casting\.` +
		`|You regain your concentration and continue your casting\.` +
		`|.+'s song ends abruptly\.|Your song ends abruptly\.` +
		`|.+ performs? an exceptional heal! \(\d+\)` +
		`|.+ begins to glow\.` +
		`|.+ lets loose a piercing blast\.)$`)
	reExp       = regexp.MustCompile(`^You gain(?:ed)? (?:raid |party |group )?experience`)
	reCamp      = regexp.MustCompile(`^It will take (?:you )?about \d+ (?:more )?seconds to prepare your camp\.$`)
	// A guild MOTD logs as "Name - text" with no prefix.
	reGuildMOTD = regexp.MustCompile(`^[A-Z][a-z]+ - .+`)
)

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
}

func newKindClassifier() *kindClassifier {
	return &kindClassifier{motdAt: map[string]int64{}}
}

// reset forgets the MOTD state (replay start/stop, character change).
func (k *kindClassifier) reset() {
	k.mu.Lock()
	k.motdAt = map[string]int64{}
	k.mu.Unlock()
}

// classify returns the kind of a non-chat line. A nil classifier skips the
// guild MOTD guess.
func (k *kindClassifier) classify(tsMs int64, character, msg string) string {
	if k != nil {
		char := strings.ToLower(character)
		k.mu.Lock()
		at, pending := k.motdAt[char]
		delete(k.motdAt, char)
		if strings.HasPrefix(msg, motdPrefix) {
			k.motdAt[char] = tsMs
		}
		k.mu.Unlock()
		if pending && tsMs-at <= guildMOTDWindowMs && tsMs >= at && reGuildMOTD.MatchString(msg) {
			return KindSystem
		}
	}
	return classifyKind(msg)
}

// classifyKind is the stateless part of classify.
func classifyKind(msg string) string {
	for _, p := range systemPrefixes {
		if strings.HasPrefix(msg, p) {
			return KindSystem
		}
	}
	if reCamp.MatchString(msg) || reExp.MatchString(msg) {
		return KindSystem
	}
	if reLoot.MatchString(msg) || reMoney.MatchString(msg) {
		return KindLoot
	}
	if reOtherCast.MatchString(msg) || reSpellChatter.MatchString(msg) {
		return KindSpells
	}
	if ev, ok := logparser.ClassifyMessage(msg); ok {
		if kind, ok := eventKinds[ev.Type]; ok {
			return kind
		}
	}
	return KindMisc
}
