package logparser

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Zeal's abbreviated chat (its UseAbbreviatedChat setting) rewrites chat as
// "[G] [Xues]: 53 cleric lfg". Set to 2 it writes that form to the log file
// too, and nothing in PQC (chat history, chat windows, triggers, the roll
// tracker) understands it. ChatNormalizer turns those lines back into the
// game's own wording before anything else sees them.
//
// The format comes from abbreviateChat in Zeal's chat.cpp:
//
//	"[" + prefix + "] [" + sender + "]: " + message
//
// with prefixes G (guild), P (group), R (raid), S (say), Sh (shout),
// A (auction), O (ooc), B (broadcast), Fr (a tell to you), To (a tell you
// sent, sender = the recipient) and a slot number for a named channel
// ("[2] [Bob]: wts"). Your own lines carry your name instead of "You", and
// the message loses its quotes. /random's two lines become one,
// "[1-100]: 57 rolled by Bob.", which classifyMessage handles directly.

var reAbbrevChat = regexp.MustCompile(`^\[(G|P|R|S|Sh|A|O|B|Fr|To|\d+)\] \[([\w ]+)\]: (.*)$`)

// reChannelSlot reads one entry of the login "Channels: 1=General(789),2=…"
// line.
var reChannelSlot = regexp.MustCompile(`(\d+)=([A-Za-z][A-Za-z0-9\-]*)\(`)

const channelsPrefix = "Channels: "

// ChatNormalizer rewrites one character's abbreviated chat lines. It keeps
// the named channel slots from the latest "Channels:" line, since an
// abbreviated named-channel line only has the slot number. Safe for
// concurrent use.
type ChatNormalizer struct {
	self string
	// path is the log file, read back once for a "Channels:" line when a
	// named-channel line arrives before any (the tailer starts at EOF).
	path string

	mu     sync.Mutex
	slots  map[string]string
	seeded bool
}

// NewChatNormalizer returns a normalizer for self's log at path (path may
// be empty, which skips the read-back).
func NewChatNormalizer(self, path string) *ChatNormalizer {
	return &ChatNormalizer{self: self, path: path, slots: map[string]string{}}
}

// NewChatNormalizerForLog derives the character from an
// eqlog_<Char>_pq.proj.txt path.
func NewChatNormalizerForLog(path string) *ChatNormalizer {
	return NewChatNormalizer(CharacterFromLogPath(path), path)
}

// CharacterFromLogPath returns <Char> from an eqlog_<Char>_pq.proj*.txt
// path, or "" when the name doesn't have that shape.
func CharacterFromLogPath(path string) string {
	base := filepath.Base(path)
	rest, ok := strings.CutPrefix(base, "eqlog_")
	if !ok {
		return ""
	}
	if i := strings.Index(rest, "_pq.proj"); i > 0 {
		return rest[:i]
	}
	return ""
}

// Normalize returns msg (a timestamp-stripped log message) in the game's own
// wording when it is an abbreviated chat line, and msg unchanged otherwise.
// A nil normalizer only rewrites what needs no state: your own lines stay
// under your name and a named channel's slot becomes "Channel<n>".
func (n *ChatNormalizer) Normalize(msg string) string {
	if strings.HasPrefix(msg, channelsPrefix) {
		n.observeChannels(msg)
		return msg
	}
	if len(msg) < 7 || msg[0] != '[' {
		return msg
	}
	m := reAbbrevChat.FindStringSubmatch(msg)
	if m == nil {
		return msg
	}
	prefix, sender, text := m[1], m[2], m[3]
	q := "'" + text + "'"
	self := n != nil && n.self != "" && strings.EqualFold(sender, n.self)
	pick := func(out, in string) string {
		if self {
			return out + q
		}
		return sender + in + q
	}
	switch prefix {
	case "G":
		return pick("You say to your guild, ", " tells the guild, ")
	case "P":
		return pick("You tell your party, ", " tells the group, ")
	case "R":
		return pick("You tell your raid, ", " tells the raid, ")
	case "S":
		return pick("You say, ", " says, ")
	case "Sh":
		return pick("You shout, ", " shouts, ")
	case "A":
		return pick("You auction, ", " auctions, ")
	case "O":
		return pick("You say out of character, ", " says out of character, ")
	case "B":
		return sender + " BROADCASTS, " + q
	case "Fr":
		return sender + " tells you, " + q
	case "To":
		return "You told " + sender + ", " + q
	}
	// A named channel slot.
	ch := n.channel(prefix) + ":" + prefix
	if self {
		return "You tell " + ch + ", " + q
	}
	return sender + " tells " + ch + ", " + q
}

func (n *ChatNormalizer) observeChannels(msg string) {
	if n == nil {
		return
	}
	slots := parseChannelSlots(msg)
	n.mu.Lock()
	n.slots = slots
	n.seeded = true
	n.mu.Unlock()
}

func parseChannelSlots(msg string) map[string]string {
	slots := map[string]string{}
	for _, m := range reChannelSlot.FindAllStringSubmatch(strings.TrimPrefix(msg, channelsPrefix), -1) {
		slots[m[1]] = m[2]
	}
	return slots
}

// channel is the name of a named channel slot, "Channel<n>" when unknown.
func (n *ChatNormalizer) channel(slot string) string {
	if n != nil {
		n.mu.Lock()
		if !n.seeded && n.path != "" {
			n.seeded = true
			if s, ok := lastChannelSlots(n.path); ok {
				n.slots = s
			}
		}
		name := n.slots[slot]
		n.mu.Unlock()
		if name != "" {
			return name
		}
	}
	return "Channel" + slot
}

// channelScanCap bounds the read-back for a "Channels:" line. It is logged
// at every login, so a few MB covers any normal session.
const channelScanCap = 8 << 20

// lastChannelSlots reads path backward for its latest "Channels:" line.
func lastChannelSlots(path string) (map[string]string, bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close() //nolint:errcheck
	info, err := f.Stat()
	if err != nil {
		return nil, false
	}
	var carry string
	pos := info.Size()
	var scanned int64
	for pos > 0 && scanned < channelScanCap {
		size := int64(lastZoneChunk)
		if size > pos {
			size = pos
		}
		pos -= size
		scanned += size
		buf := make([]byte, size)
		if _, err := f.ReadAt(buf, pos); err != nil && !errors.Is(err, io.EOF) {
			return nil, false
		}
		lines := strings.Split(string(buf)+carry, "\n")
		first := 0
		if pos > 0 {
			first = 1
			carry = lines[0]
		}
		for i := len(lines) - 1; i >= first; i-- {
			_, msg, ok := ParseRawLine(strings.TrimRight(lines[i], "\r"))
			if ok && strings.HasPrefix(msg, channelsPrefix) {
				return parseChannelSlots(msg), true
			}
		}
	}
	return nil, false
}

// ParseRawLine is the package ParseRawLine with abbreviated chat
// normalized. A nil normalizer works (see Normalize).
func (n *ChatNormalizer) ParseRawLine(line string) (ts time.Time, msg string, ok bool) {
	ts, msg, ok = ParseRawLine(line)
	if ok {
		msg = n.Normalize(msg)
	}
	return ts, msg, ok
}

// ParseLine is the package ParseLine with abbreviated chat normalized, so
// the event (and its Message) carry the game's wording.
func (n *ChatNormalizer) ParseLine(line string) (LogEvent, bool) {
	ts, msg, ok := n.ParseRawLine(line)
	if !ok {
		return LogEvent{}, false
	}
	ev, ok := classifyMessage(msg)
	if !ok {
		return LogEvent{}, false
	}
	ev.Timestamp = ts
	ev.Message = msg
	return ev, true
}
