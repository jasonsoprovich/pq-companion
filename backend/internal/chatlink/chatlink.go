// Package chatlink reads item links out of Zeal's pipe chat text.
//
// The game marks an item link as 0x12, a 7-character code (one digit, then
// the item id in six characters), the link text, 0x12. Zeal's pipe (type 0)
// sends the chat line with the non-printable bytes dropped, so a link arrives
// as "0001746Crown of Narandi": the code glued to the text, with no end
// marker. The log has the same line with the code gone. Some links pad the
// id with trailing spaces instead of leading zeros ("016355 Ornate Silk Robe
// Pattern"), and some carry text that is not the item's name (raid macros
// color a target name by wrapping it in a link to some unrelated item).
//
// A code only counts as a link when the database name for its id follows it
// exactly, so numbers players type stay text. A code for a real item whose
// text is something else is still removed from the plain text, so the line
// matches its log copy, but gets no link: the text's end is unknown.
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

// HasCandidate reports whether text may hold a link code, the cheap
// pre-check before Parse.
func HasCandidate(text string) bool {
	for i := 0; i+7 <= len(text); i++ {
		if _, ok := codeAt(text, i); ok {
			return true
		}
	}
	return false
}

// codeAt reads a link code starting at text[i]: a digit, then six
// characters holding the id as digits with optional trailing spaces. The
// code must not follow a digit.
func codeAt(text string, i int) (id int, ok bool) {
	if i+7 > len(text) || !isDigit(text[i]) || (i > 0 && isDigit(text[i-1])) {
		return 0, false
	}
	f := text[i+1 : i+7]
	n := 0
	for n < len(f) && isDigit(f[n]) {
		n++
	}
	if n == 0 {
		return 0, false
	}
	for j := n; j < len(f); j++ {
		if f[j] != ' ' {
			return 0, false
		}
	}
	id, err := strconv.Atoi(f[:n])
	return id, err == nil
}

// Parse returns text with every link code removed, and the links. Text
// without a code for a known item comes back unchanged with nil links.
func Parse(text string, name NameFunc) (string, []Link) {
	if !HasCandidate(text) {
		return text, nil
	}
	var out []byte
	var links []Link
	units := 0 // UTF-16 length of out
	last := 0  // bytes of text copied to out so far
	for i := 0; i+7 <= len(text); {
		id, ok := codeAt(text, i)
		if !ok {
			i++
			continue
		}
		n, ok := name(id)
		if !ok || n == "" {
			i++
			continue
		}
		if out == nil {
			out = make([]byte, 0, len(text))
		}
		units += utf16Len(text[last:i])
		out = append(out, text[last:i]...)
		i += 7
		last = i
		if len(text)-i < len(n) || text[i:i+len(n)] != n {
			// A known item's code with other text after it: drop the
			// code only.
			continue
		}
		links = append(links, Link{ItemID: id, Name: n, Start: units})
		out = append(out, n...)
		units += utf16Len(n)
		i += len(n)
		last = i
	}
	if out == nil {
		return text, nil
	}
	out = append(out, text[last:]...)
	return string(out), links
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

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
