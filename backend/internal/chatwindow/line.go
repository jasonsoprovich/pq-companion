package chatwindow

import (
	"fmt"
	"strings"
	"time"

	"github.com/jasonsoprovich/pq-companion/backend/internal/chat"
	"github.com/jasonsoprovich/pq-companion/backend/internal/linematch"
)

// lineFromLog builds a Line from a live log message (timestamp stripped).
// self is the active character. A non-chat line gets its Kind from kc when
// kc is non-nil (classifying costs a regex pass, so callers skip it when no
// window takes other lines).
func lineFromLog(ts time.Time, msg, self string, kc *kindClassifier) Line {
	msg = strings.TrimRight(msg, "\r\n")
	if c, ok := linematch.ClassifyChat(msg, self); ok {
		return chatLine(ts.UnixMilli(), self, c.Channel, c.Direction, c.Speaker, c.Peer, c.Message)
	}
	l := Line{TS: ts.UnixMilli(), Character: self, Channel: ChannelOther, Text: msg}
	if kc != nil {
		c := kc.classifyLine(l.TS, self, msg)
		l.Kind, l.Who, l.Con = c.kind, c.who, c.con
	}
	l.Alert = reNPCAlert.MatchString(msg)
	return l
}

// Zeal's machine messages: nameplate tags ("ZEALTAG | SLOW | a gnoll |
// 123", or the newer "ZT | …") and map markers ("ZEAL_MAP: /map marker
// …"), sent through raid or group say for other Zeal clients to read.
var zealSpamPrefixes = []string{"ZEALTAG | ", "ZT | ", "ZEAL_MAP: "}

func isZealSpam(message string) bool {
	for _, p := range zealSpamPrefixes {
		if strings.HasPrefix(message, p) {
			return true
		}
	}
	return false
}

// lineFromHistory rebuilds a Line from a chat history row (whose ts is in
// seconds). It goes through the same builder as a live line, so the two
// match and dedupe alike.
func lineFromHistory(m chat.Message) Line {
	speaker := m.Peer
	if m.Direction == chat.DirectionOut {
		speaker = m.Character
	}
	return chatLine(m.TS*1000, m.Character, m.Channel, m.Direction, speaker, m.Peer, m.Message)
}

// chatLine builds a chat line, or a KindZeal other line when the message is
// Zeal's (so tag spam leaves raid say however the line arrived).
func chatLine(tsMs int64, character, channel, direction, speaker, peer, message string) Line {
	l := Line{
		TS:        tsMs,
		Character: character,
		Channel:   channel,
		Direction: direction,
		Speaker:   speaker,
		Message:   message,
	}
	if channel == ChannelTell {
		l.Peer = peer
	}
	l.Text = chatText(l)
	if isZealSpam(message) {
		return Line{TS: tsMs, Character: character, Channel: ChannelOther, Kind: KindZeal, Text: l.Text}
	}
	return l
}

// chatText is the standard text of a chat line, the same however the line
// arrived: one space after the comma (raid lines log two), a named channel's
// slot number dropped and its name capitalized ("General:1" → "General").
func chatText(l Line) string {
	out := l.Direction == chat.DirectionOut
	q := "'" + l.Message + "'"
	switch l.Channel {
	case ChannelTell:
		if out {
			return fmt.Sprintf("You told %s, %s", l.Peer, q)
		}
		return fmt.Sprintf("%s tells you, %s", l.Speaker, q)
	case ChannelGuild:
		if out {
			return "You say to your guild, " + q
		}
		return l.Speaker + " tells the guild, " + q
	case ChannelRaid:
		if out {
			return "You tell your raid, " + q
		}
		return l.Speaker + " tells the raid, " + q
	case ChannelGroup:
		if out {
			return "You tell your party, " + q
		}
		return l.Speaker + " tells the group, " + q
	case ChannelOOC:
		if out {
			return "You say out of character, " + q
		}
		return l.Speaker + " says out of character, " + q
	case ChannelAuction:
		if out {
			return "You auction, " + q
		}
		return l.Speaker + " auctions, " + q
	case ChannelShout:
		if out {
			return "You shout, " + q
		}
		return l.Speaker + " shouts, " + q
	case ChannelSay:
		if out {
			return "You say, " + q
		}
		return l.Speaker + " says, " + q
	}
	name := chat.CapitalizeName(l.Channel)
	if out {
		return fmt.Sprintf("You tell %s, %s", name, q)
	}
	return fmt.Sprintf("%s tells %s, %s", l.Speaker, name, q)
}

// lineKey identifies a line for deduplication where chat history and live
// lines meet. History only keeps whole seconds.
type lineKey struct {
	sec                                                   int64
	character, channel, direction, peer, speaker, message string
}

func keyOf(l Line) lineKey {
	return lineKey{
		sec:       l.TS / 1000,
		character: strings.ToLower(l.Character),
		channel:   l.Channel,
		direction: l.Direction,
		peer:      strings.ToLower(l.Peer),
		speaker:   strings.ToLower(l.Speaker),
		message:   l.Message,
	}
}

// isChat reports whether a line is chat (not ChannelOther).
func (l Line) isChat() bool { return l.Channel != ChannelOther }

// kind is a non-chat line's kind, misc when unset (a line stored before
// kinds existed, or one built without a classifier).
func (l Line) kind() string {
	if l.Kind == "" {
		return KindMisc
	}
	return l.Kind
}

// trimBuckets keeps the newest max chat lines and the newest max non-chat
// lines, in order. Two buckets, so a flood of combat lines can't push chat
// out of a window that takes both (chat refills from history only on a
// character change; other lines never do). Returns lines itself when
// nothing goes.
func trimBuckets(lines []Line, max int) []Line {
	if max <= 0 || len(lines) <= max {
		return lines
	}
	chat, other := 0, 0
	for i := range lines {
		if lines[i].isChat() {
			chat++
		} else {
			other++
		}
	}
	if chat <= max && other <= max {
		return lines
	}
	dropChat, dropOther := chat-max, other-max
	out := make([]Line, 0, len(lines)-maxInt(dropChat, 0)-maxInt(dropOther, 0))
	for _, l := range lines {
		if l.isChat() {
			if dropChat > 0 {
				dropChat--
				continue
			}
		} else if dropOther > 0 {
			dropOther--
			continue
		}
		out = append(out, l)
	}
	return out
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
