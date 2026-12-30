package trigger

import (
	"slices"
	"strings"
	"testing"
)

// Each class's keywords must be exactly the ones the client's /discipline
// usage string lists (eqstr_en.txt 12996-13003).
func TestDisciplinesForClass_MatchesClientKeywords(t *testing.T) {
	want := map[int]string{
		ClassWarrior:      "resistant|fearless|evasive|charge|mightystrike|defensive|furious|precise|fellstrike|fortitude|aggressive",
		ClassBeastlord:    "resistant|fearless|protectivespirit|beastialrage",
		ClassMonk:         "resistant|fearless|stonestance|thunderkick|whirlwind|voiddance|innerflame|hundredfist|silentfist|ashenhand",
		ClassRogue:        "resistant|fearless|counterattack|deadeye|nimble|kinesthetics|blindingspeed|duelist",
		ClassPaladin:      "resistant|fearless|holyforge|sanctification",
		ClassRanger:       "resistant|fearless|trueshot|weaponshield",
		ClassShadowknight: "resistant|fearless|unholyaura|leechcurse",
		ClassBard:         "resistant|fearless|deftdance|puretone",
	}
	for class := -1; class <= 15; class++ {
		got := []string{}
		for _, d := range DisciplinesForClass(class) {
			if d.Name == "" || d.Level <= 0 {
				t.Errorf("class %d: incomplete entry %+v", class, d)
			}
			got = append(got, d.Keyword)
		}
		exp := []string{}
		if s := want[class]; s != "" {
			exp = strings.Split(s, "|")
		}
		slices.Sort(got)
		slices.Sort(exp)
		if !slices.Equal(got, exp) {
			t.Errorf("class %d: got %v, want %v", class, got, exp)
		}
	}
}
