package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// The report's CHAT ITEM LINKS section checks whether in-game item links keep
// their item id in Zeal's pipe chat text (type 0), which the log file strips.
// In the game's string a link is 0x12, one digit, a 6-digit id, the name,
// 0x12. Zeal's pipe drops non-printable bytes, so it should arrive as
// "0013073Bone Chips"; the optional \x12 covers a Zeal that keeps them.
// The name's end marker is gone too, so each id's text runs to the next id
// (or the end of the line); the database name is checked as its prefix.
var reportLink = regexp.MustCompile("\x12?(\\d)(\\d{6})[A-Za-z`']")

// reportChatSamples is how many plain chat lines go in the events list, so a
// run with no links still shows what the pipe's chat text looks like.
const reportChatSamples = 25

type chatLinkHit struct {
	at   time.Time
	id   int
	rest string // text after the digits: the name and whatever follows
	raw  string
	name string // database name for id; "" = not found or no database
}

type chatLinks struct {
	db      *sql.DB
	dbNote  string
	lines   int
	samples int
	hits    []chatLinkHit
}

// openItemsDB opens quarm.db read-only for the name check. A missing file
// isn't an error: the report says the check was skipped.
func openItemsDB(path string) (*sql.DB, string) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Sprintf("name check skipped: no %s (run from the backend folder, or pass -db)", path)
	}
	d, err := sql.Open("sqlite", "file:"+path+"?mode=ro&immutable=1")
	if err == nil {
		err = d.Ping()
	}
	if err != nil {
		return nil, fmt.Sprintf("name check skipped: %v", err)
	}
	return d, "names checked against " + path
}

func (c *chatLinks) itemName(id int) string {
	if c.db == nil {
		return ""
	}
	var name string
	if err := c.db.QueryRow(`SELECT name FROM items WHERE id = ?`, id).Scan(&name); err != nil {
		return ""
	}
	return name
}

// add takes one type 0 payload; event records a line in the report.
func (c *chatLinks) add(data string, now time.Time, event func(time.Time, string, ...any)) {
	var m struct {
		Type int    `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal([]byte(data), &m); err != nil {
		event(now, "chat: undecodable type 0 payload %q", data)
		return
	}
	c.lines++
	found := reportLink.FindAllStringSubmatchIndex(m.Text, -1)
	if len(found) == 0 {
		if c.samples < reportChatSamples {
			c.samples++
			event(now, "chat sample (color %d): %q", m.Type, m.Text)
		}
		return
	}
	for i, f := range found {
		end := len(m.Text)
		if i+1 < len(found) {
			end = found[i+1][0]
		}
		flag := m.Text[f[2]:f[3]]
		id, _ := strconv.Atoi(m.Text[f[4]:f[5]])
		rest := strings.TrimRight(m.Text[f[5]:end], "\x12")
		h := chatLinkHit{at: now, id: id, rest: rest, raw: m.Text, name: c.itemName(id)}
		c.hits = append(c.hits, h)
		verdict := "no database name to check"
		switch {
		case h.name != "" && strings.HasPrefix(h.rest, h.name):
			verdict = fmt.Sprintf("MATCH %q", h.name)
		case h.name != "":
			verdict = fmt.Sprintf("MISMATCH: id %d is %q", id, h.name)
		case c.db != nil:
			verdict = fmt.Sprintf("id %d not in the database", id)
		}
		event(now, "chat LINK id=%d flag=%s %s: %q", id, flag, verdict, m.Text)
	}
}

func (c *chatLinks) render(w func(string, ...any), check func(bool, string, ...any)) {
	matched, mismatched := 0, 0
	for _, h := range c.hits {
		if h.name == "" {
			continue
		}
		if strings.HasPrefix(h.rest, h.name) {
			matched++
		} else {
			mismatched++
		}
	}
	w("CHAT ITEM LINKS (pipe type 0 chat text)")
	check(c.lines > 0, "chat lines from the pipe: %d", c.lines)
	check(len(c.hits) > 0, "item link ids found: %d", len(c.hits))
	check(matched > 0 && mismatched == 0, "ids whose database name follows the digits: %d, mismatched: %d", matched, mismatched)
	w("      %s", c.dbNote)
	switch {
	case c.lines == 0:
		w("      VERDICT: no chat came through the pipe. Is the Zeal pipe on?")
	case len(c.hits) == 0:
		w("      VERDICT: no link ids seen. If you linked items, ids don't survive;")
		w("      the chat samples in the events list show what the pipe sends.")
	case matched > 0 && mismatched == 0:
		w("      VERDICT: item link ids survive. Exact clickable links are possible.")
	default:
		w("      VERDICT: ids found but not all names line up; see the chat LINK events.")
	}
}
