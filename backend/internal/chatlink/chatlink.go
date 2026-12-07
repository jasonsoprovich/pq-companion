// Package chatlink reads item links out of Zeal's pipe chat text.
//
// The game marks an item link as 0x12, one digit, the 6-digit item id, the
// item name, 0x12. Zeal's pipe (type 0) sends the chat line with the
// non-printable bytes dropped, so a link arrives as "0001746Crown of
// Narandi": seven digits glued to the name, with no end marker. The log has
// the same line with the digits gone. A candidate only counts as a link when
// the database name for its id follows the digits exactly, so numbers players
// type stay text.
package chatlink

import (
	"container/list"
	"strconv"
	"sync"
	"unicode/utf16"
)

// Link is one item link in a plain line.
type Link struct {
	ItemID int    `json:"item_id"`
	Name   string `json:"name"`
	// Start is the name's offset in the plain text in UTF-16 code units,
	// so it is a JavaScript string index as is.
	Start int `json:"start"`
}

// NameFunc returns an item's database name.
type NameFunc func(id int) (string, bool)

// HasCandidate reports whether text has a run of at least seven digits, the
// cheap pre-check before Parse.
func HasCandidate(text string) bool {
	run := 0
	for i := 0; i < len(text); i++ {
		if c := text[i]; c >= '0' && c <= '9' {
			run++
			if run >= 7 {
				return true
			}
		} else {
			run = 0
		}
	}
	return false
}

// Parse returns text with every confirmed link's digits removed, and the
// links. Text without a confirmed link comes back unchanged with nil links.
func Parse(text string, name NameFunc) (string, []Link) {
	if !HasCandidate(text) {
		return text, nil
	}
	var out []byte
	var links []Link
	units := 0 // UTF-16 length of out
	last := 0  // bytes of text copied to out so far
	for i := 0; i+7 <= len(text); {
		if !allDigits(text[i:i+7]) || (i > 0 && isDigit(text[i-1])) {
			i++
			continue
		}
		id, _ := strconv.Atoi(text[i+1 : i+7])
		n, ok := name(id)
		if !ok || n == "" || len(text)-(i+7) < len(n) || text[i+7:i+7+len(n)] != n {
			i++
			continue
		}
		if out == nil {
			out = make([]byte, 0, len(text))
		}
		units += utf16Len(text[last:i])
		out = append(out, text[last:i]...)
		links = append(links, Link{ItemID: id, Name: n, Start: units})
		out = append(out, n...)
		units += utf16Len(n)
		i += 7 + len(n)
		last = i
	}
	if links == nil {
		return text, nil
	}
	out = append(out, text[last:]...)
	return string(out), links
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	return true
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += len(utf16.Encode([]rune{r}))
	}
	return n
}

// Shift moves links by delta UTF-16 units and drops any that would start
// before 0, for rebasing offsets from a whole line onto part of it.
func Shift(links []Link, delta int) []Link {
	var out []Link
	for _, l := range links {
		l.Start += delta
		if l.Start >= 0 {
			out = append(out, l)
		}
	}
	return out
}

// UTF16Len is the length of s in UTF-16 code units.
func UTF16Len(s string) int { return utf16Len(s) }

// CachedNames wraps a lookup in a small LRU, so repeat loot doesn't hit the
// database every time. Misses are cached too.
func CachedNames(lookup NameFunc, size int) NameFunc {
	type entry struct {
		id   int
		name string
		ok   bool
	}
	var mu sync.Mutex
	order := list.New()
	byID := map[int]*list.Element{}
	return func(id int) (string, bool) {
		mu.Lock()
		if el, ok := byID[id]; ok {
			order.MoveToFront(el)
			e := el.Value.(entry)
			mu.Unlock()
			return e.name, e.ok
		}
		mu.Unlock()
		n, ok := lookup(id)
		mu.Lock()
		defer mu.Unlock()
		if _, dup := byID[id]; !dup {
			byID[id] = order.PushFront(entry{id, n, ok})
			if order.Len() > size {
				old := order.Back()
				order.Remove(old)
				delete(byID, old.Value.(entry).id)
			}
		}
		return n, ok
	}
}
