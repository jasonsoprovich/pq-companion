package chatlink

import (
	"reflect"
	"testing"
)

var names = map[int]string{
	26657: "Enormous Croc Tooth",
	1746:  "Crown of Narandi",
	10249: "Earthtoned Band",
	16354: "Ornate Silk Turban Pattern",
	1158:  "Salindrite Dagger",
	10037: "Diamond",
}

func lookup(id int) (string, bool) { n, ok := names[id]; return n, ok }

func TestParse(t *testing.T) {
	for _, tt := range []struct {
		in, plain string
		links     []Link
	}{
		{"--Darkclaw has looted a 0026657Enormous Croc Tooth.--",
			"--Darkclaw has looted a Enormous Croc Tooth.--",
			[]Link{{26657, "Enormous Croc Tooth", 24}}},
		{"Darkclaw tells the guild, 'ran 222 0010249Earthtoned Band'",
			"Darkclaw tells the guild, 'ran 222 Earthtoned Band'",
			[]Link{{10249, "Earthtoned Band", 35}}},
		{"Kario tells General:1, 'WTS 0001746Crown of Narandi  15k'",
			"Kario tells General:1, 'WTS Crown of Narandi  15k'",
			[]Link{{1746, "Crown of Narandi", 28}}},
		// A player-typed 6-digit number is not a link.
		{"Slizzar tells General:1, 'WTS 0001158Salindrite Dagger/WTB 016355 Ornate Silk Robe Pattern pst'",
			"Slizzar tells General:1, 'WTS Salindrite Dagger/WTB 016355 Ornate Silk Robe Pattern pst'",
			[]Link{{1158, "Salindrite Dagger", 30}}},
		// Two links, adjacent.
		{"x 0010037Diamond0010037Diamond y", "x DiamondDiamond y",
			[]Link{{10037, "Diamond", 2}, {10037, "Diamond", 9}}},
		// Unknown id, and a known id without its name after it.
		{"'0999999Nothing and 0010037Ruby'", "'0999999Nothing and 0010037Ruby'", nil},
		// Digits longer than seven don't start a link mid-run.
		{"12340010037Diamond", "12340010037Diamond", nil},
		// An emoji (two UTF-16 units) before a link.
		{"😀 0010037Diamond", "😀 Diamond", []Link{{10037, "Diamond", 3}}},
	} {
		plain, links := Parse(tt.in, lookup)
		if plain != tt.plain || !reflect.DeepEqual(links, tt.links) {
			t.Errorf("Parse(%q) = %q %v, want %q %v", tt.in, plain, links, tt.plain, tt.links)
		}
	}
}

func TestCachedNames(t *testing.T) {
	calls := 0
	f := CachedNames(func(id int) (string, bool) { calls++; return lookup(id) }, 2)
	f(1746)
	f(1746)
	f(10037)
	f(99)
	f(1746) // evicted by 99
	if calls != 4 {
		t.Fatalf("calls = %d, want 4", calls)
	}
}
