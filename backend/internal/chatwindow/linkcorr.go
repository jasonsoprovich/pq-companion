package chatwindow

import (
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/jasonsoprovich/pq-companion/backend/internal/chatlink"
)

// Item links in chat windows come from Zeal's pipe chat (type 0), which has
// each link's item id; the log line has the same text with the ids gone.
// The pipe reader and the log tailer run separately, so each log line is
// paired with its pipe line here:
//
//   - Every pipe chat line is buffered (linked or not) under a match key,
//     so occurrences pair strictly in order.
//   - A log line takes the oldest buffered entry with its key. With none
//     while pipe chat is live, it is held up to linkHold (in order: nothing
//     passes a held line), then released plain and remembered as an orphan
//     that a late pipe line consumes instead of buffering.
//   - Whenever pairing becomes uncertain (an orphan or pipe entry expires
//     unpaired, or the buffer overflows) the key is poisoned: its lines
//     stay plain until the next resync (zone change, character switch,
//     replay, pipe reconnect). A wrong item is worse than no link. Past
//     poisonCap keys the oldest poison is forgotten, so a long fight can't
//     turn every link off.
const (
	linkHold      = 300 * time.Millisecond
	linkRetention = 15 * time.Second
	linkLive      = 10 * time.Second
	linkCap       = 512
	poisonCap     = 4096
)

type pipeEntry struct {
	key   string
	links []chatlink.Link
	at    time.Time
}

type orphan struct {
	key string
	at  time.Time
}

// linkCorrelator is the pairing state. Guarded by Engine.mu.
type linkCorrelator struct {
	pipe     []pipeEntry
	orphans  []orphan
	poisoned map[string]bool
	// poisonOrder is poisoned's keys, oldest first, for eviction.
	poisonOrder []string
	lastPipe    time.Time
	gen         int64
}

func newLinkCorrelator() *linkCorrelator {
	return &linkCorrelator{poisoned: map[string]bool{}}
}

func (c *linkCorrelator) reset() {
	c.pipe, c.orphans = nil, nil
	c.poisoned = map[string]bool{}
	c.poisonOrder = nil
	c.lastPipe = time.Time{}
	c.gen++
}

// live reports whether pipe chat is flowing, so an unpaired log line is
// worth holding.
func (c *linkCorrelator) live(now time.Time) bool {
	return !c.lastPipe.IsZero() && now.Sub(c.lastPipe) < linkLive
}

// active reports whether pairing runs at all: pipe chat seen since the last
// reset.
func (c *linkCorrelator) active() bool { return !c.lastPipe.IsZero() }

func (c *linkCorrelator) poison(key, why string) {
	if c.poisoned[key] {
		return
	}
	c.poisoned[key] = true
	c.poisonOrder = append(c.poisonOrder, key)
	slog.Debug("chatwindow: item link pairing uncertain, key left plain", "why", why, "key", key)
	if len(c.poisonOrder) > poisonCap {
		drop := len(c.poisonOrder) - poisonCap
		for _, k := range c.poisonOrder[:drop] {
			delete(c.poisoned, k)
		}
		c.poisonOrder = append([]string(nil), c.poisonOrder[drop:]...)
	}
	c.pipe = filterPipe(c.pipe, func(p pipeEntry) bool { return p.key != key })
	c.orphans = filterOrphans(c.orphans, func(o orphan) bool { return o.key != key })
}

func (c *linkCorrelator) expire(now time.Time) {
	for len(c.pipe) > 0 && now.Sub(c.pipe[0].at) >= linkRetention {
		c.poison(c.pipe[0].key, "pipe line never logged")
	}
	for len(c.orphans) > 0 && now.Sub(c.orphans[0].at) >= linkRetention {
		c.poison(c.orphans[0].key, "log line never piped")
	}
}

// addPipe records one pipe chat line.
func (c *linkCorrelator) addPipe(key string, links []chatlink.Link, now time.Time) {
	c.lastPipe = now
	c.expire(now)
	if c.poisoned[key] {
		return
	}
	for i, o := range c.orphans {
		if o.key == key {
			// Its log line already went out plain.
			c.orphans = append(c.orphans[:i:i], c.orphans[i+1:]...)
			return
		}
	}
	c.pipe = append(c.pipe, pipeEntry{key: key, links: links, at: now})
	if len(c.pipe) > linkCap {
		c.poison(c.pipe[0].key, "buffer full")
	}
}

// take pairs a log line: settled is false when no pipe entry is there yet.
// A poisoned key settles with no links.
func (c *linkCorrelator) take(key string, now time.Time) (links []chatlink.Link, settled bool) {
	c.expire(now)
	if c.poisoned[key] {
		return nil, true
	}
	for i, p := range c.pipe {
		if p.key == key {
			c.pipe = append(c.pipe[:i:i], c.pipe[i+1:]...)
			return p.links, true
		}
	}
	return nil, false
}

// addOrphan remembers a log line released without its pipe line.
func (c *linkCorrelator) addOrphan(key string, now time.Time) {
	if c.poisoned[key] {
		return
	}
	c.orphans = append(c.orphans, orphan{key: key, at: now})
	if len(c.orphans) > linkCap {
		c.poison(c.orphans[0].key, "buffer full")
	}
}

func filterPipe(in []pipeEntry, keep func(pipeEntry) bool) []pipeEntry {
	out := in[:0]
	for _, p := range in {
		if keep(p) {
			out = append(out, p)
		}
	}
	return out
}

func filterOrphans(in []orphan, keep func(orphan) bool) []orphan {
	out := in[:0]
	for _, o := range in {
		if keep(o) {
			out = append(out, o)
		}
	}
	return out
}

// reNamedSlot reads a named channel's slot number from the raw line
// ("Kario tells General:1, '…'", "You tell General:1, '…'"). Line keeps
// only the channel name, and the abbreviated-log normalizer may not know
// it ("Channel1:1"), so named channels pair by slot.
var reNamedSlot = regexp.MustCompile(`^(?:You tell|\S+ tells) \S+:(\d+), `)

// linkKey is the pairing key for a line built from raw.
func linkKey(raw string, l Line) string {
	if !l.isChat() {
		// Zeal's pipe sends other players' melee as "X hits Y for 43"; the
		// log adds " points of damage.". Unpaired, each hit poisoned a key
		// and held up the lines behind it.
		return "o|" + strings.TrimSuffix(l.Text, " points of damage.")
	}
	ch := l.Channel
	if m := reNamedSlot.FindStringSubmatch(raw); m != nil {
		ch = "#" + m[1]
	}
	return strings.Join([]string{
		"c", ch, l.Direction, strings.ToLower(l.Speaker), strings.ToLower(l.Peer), l.Message,
	}, "|")
}

// rebaseLinks moves links found in the whole plain line onto the part a
// Line keeps them against: Message for chat, Text otherwise. Links outside
// the message are dropped.
func rebaseLinks(plain string, l Line, links []chatlink.Link) []chatlink.Link {
	if len(links) == 0 {
		return nil
	}
	if !l.isChat() {
		return links
	}
	i := strings.LastIndex(plain, "'"+l.Message+"'")
	if i < 0 {
		return nil
	}
	start := chatlink.UTF16Len(plain[:i+1])
	end := chatlink.UTF16Len(l.Message)
	var out []chatlink.Link
	for _, k := range chatlink.Shift(links, -start) {
		if k.Start+chatlink.UTF16Len(k.Name) <= end {
			out = append(out, k)
		}
	}
	return out
}

// heldLine is a log line waiting for its pipe line.
type heldLine struct {
	line     Line
	key      string
	deadline time.Time
	settled  bool
}

// ── engine side ─────────────────────────────────────────────────────────────

// SetItemNames turns item links on: lookup gives an item's database name.
func (e *Engine) SetItemNames(lookup chatlink.NameFunc) {
	e.mu.Lock()
	e.itemNames = lookup
	e.mu.Unlock()
}

// OnLink is called (outside the engine lock) for every pipe chat line that
// carries a confirmed item link.
func (e *Engine) OnLink(fn func()) {
	e.mu.Lock()
	e.onLink = fn
	e.mu.Unlock()
}

// AddPipeChat takes one Zeal pipe chat line (type 0) from character.
func (e *Engine) AddPipeChat(character, text string) {
	self := e.self()
	if self == "" || !strings.EqualFold(character, self) {
		return
	}
	e.mu.Lock()
	names, gen, replaying := e.itemNames, e.links.gen, e.replaySaved != nil
	e.mu.Unlock()
	if names == nil || replaying {
		return
	}
	text = strings.TrimRight(text, "\r\n")
	plain, links := chatlink.Parse(text, names)
	line := lineFromLog(e.now(), plain, self, nil)
	key := linkKey(plain, line)
	links = rebaseLinks(plain, line, links)

	var notify func()
	e.mu.Lock()
	if e.links.gen != gen || e.replaySaved != nil {
		e.mu.Unlock()
		return
	}
	now := e.now()
	e.links.addPipe(key, links, now)
	if len(links) > 0 {
		notify = e.onLink
	}
	e.settleHeldLocked(now)
	e.mu.Unlock()
	if notify != nil {
		notify()
	}
}

// SimulatePipeChat feeds text as if Zeal's pipe sent it for the active
// character: a developer tool for testing item links without Zeal.
func (e *Engine) SimulatePipeChat(text string) {
	e.AddPipeChat(e.self(), text)
}

// ResyncLinks clears item link pairing: held lines go out as they are and
// poisoned keys are forgotten. Call on zone changes and pipe reconnects
// (character switches and replays do it themselves).
func (e *Engine) ResyncLinks() {
	e.mu.Lock()
	e.resyncLinksLocked()
	e.mu.Unlock()
}

func (e *Engine) resyncLinksLocked() {
	for _, h := range e.held {
		e.deliverLocked(h.line)
	}
	e.held = nil
	if e.holdTimer != nil {
		e.holdTimer.Stop()
	}
	e.links.reset()
}

// pairLocked handles one live log line: delivered now, or held for its
// pipe line.
func (e *Engine) pairLocked(raw string, line Line) {
	if e.itemNames == nil || !e.links.active() || !e.anyLinksLocked() {
		e.deliverLocked(line)
		return
	}
	now := e.now()
	key := linkKey(raw, line)
	h := heldLine{line: line, key: key}
	// A line no window shows has nothing to wait for: its links would
	// never be seen, and holding it would hold up every line behind it.
	// It still takes (or leaves an orphan for) its pipe line so pairing
	// stays in step.
	shown := e.shownAnywhereLocked(&line)
	if links, ok := e.links.take(key, now); ok {
		h.line.Links, h.settled = links, true
	} else if !e.links.live(now) || !shown {
		e.links.addOrphan(key, now)
		h.settled = true
	} else {
		h.deadline = now.Add(linkHold)
	}
	if h.settled && (len(e.held) == 0 || !shown) {
		e.deliverLocked(h.line)
		return
	}
	e.held = append(e.held, h)
	e.releaseHeldLocked(now)
}

// shownAnywhereLocked reports whether an enabled window would show l.
func (e *Engine) shownAnywhereLocked(l *Line) bool {
	for _, w := range e.windows {
		cw := e.comp[w.Def.ID]
		if w.Def.Enabled && cw != nil && cw.evaluate(l).shown() {
			return true
		}
	}
	return false
}

// anyLinksLocked reports whether an enabled window shows item links.
func (e *Engine) anyLinksLocked() bool {
	for _, w := range e.windows {
		if w.Def.Enabled && !w.Def.Appearance.NoItemLinks {
			return true
		}
	}
	return false
}

// settleHeldLocked pairs held lines with newly arrived pipe entries, in
// order, then releases what it can.
func (e *Engine) settleHeldLocked(now time.Time) {
	for i := range e.held {
		h := &e.held[i]
		if h.settled {
			continue
		}
		if links, ok := e.links.take(h.key, now); ok {
			h.line.Links, h.settled = links, true
		}
	}
	e.releaseHeldLocked(now)
}

// releaseHeldLocked delivers the settled or expired lines at the front of
// the hold queue and arms the timer for the next deadline.
func (e *Engine) releaseHeldLocked(now time.Time) {
	n := 0
	for ; n < len(e.held); n++ {
		h := &e.held[n]
		if !h.settled {
			if now.Before(h.deadline) {
				break
			}
			e.links.addOrphan(h.key, now)
		}
		e.deliverLocked(h.line)
	}
	if n > 0 {
		e.held = append(e.held[:0:0], e.held[n:]...)
	}
	if len(e.held) == 0 {
		return
	}
	d := e.held[0].deadline.Sub(now)
	if d < time.Millisecond {
		d = time.Millisecond
	}
	if e.holdTimer == nil {
		e.holdTimer = time.AfterFunc(d, e.drainHeld)
	} else {
		e.holdTimer.Reset(d)
	}
}

// drainHeld releases expired held lines when no new input arrives.
func (e *Engine) drainHeld() {
	e.mu.Lock()
	e.releaseHeldLocked(e.now())
	e.mu.Unlock()
}
