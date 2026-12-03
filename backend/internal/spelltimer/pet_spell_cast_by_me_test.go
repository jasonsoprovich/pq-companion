package spelltimer

import (
	"testing"
	"time"

	"github.com/jasonsoprovich/pq-companion/backend/internal/db"
	"github.com/jasonsoprovich/pq-companion/backend/internal/logparser"
	"github.com/jasonsoprovich/pq-companion/backend/internal/ws"
)

// A mage casting Burnout with a mob targeted: the spell lands on the pet, not
// the target the Zeal pipe recorded at cast time. Cast by me must still keep
// the timer.
func TestCastByMe_PetSpellIgnoresCastTarget(t *testing.T) {
	database, err := db.Open("../../data/quarm.db")
	if err != nil {
		t.Skipf("quarm.db not available: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	msgs, err := database.LoadCastMessages()
	if err != nil {
		t.Fatalf("load cast messages: %v", err)
	}
	idx := make([]logparser.CastMessage, 0, len(msgs))
	for _, m := range msgs {
		idx = append(idx, logparser.CastMessage{
			SpellID:     m.SpellID,
			SpellName:   m.SpellName,
			CastOnYou:   m.CastOnYou,
			CastOnOther: m.CastOnOther,
		})
	}
	logparser.SetCastIndex(logparser.NewCastIndex(idx))
	t.Cleanup(func() { logparser.SetCastIndex(nil) })

	const mageClassLevelsIdx = 12
	for _, spell := range []string{"Burnout", "Burnout III", "Burnout V"} {
		e := NewEngine(ws.NewHub(), database,
			func() (string, string, int) { return "/eq", "Charlotte", -1 },
			func() string { return scopeCastByMe },
			func() (bool, int) { return true, mageClassLevelsIdx },
			nil, nil, nil, nil)
		e.lastPipeTarget = "a gnoll"
		castAt := time.Now().Truncate(time.Second)
		landAt := castAt.Add(3 * time.Second)
		for _, line := range []string{
			"[" + castAt.Format("Mon Jan 02 15:04:05 2006") + "] You begin casting " + spell + ".",
			"[" + landAt.Format("Mon Jan 02 15:04:05 2006") + "] Gobaner goes berserk.",
		} {
			ev, ok := logparser.ParseLine(line)
			if !ok {
				t.Fatalf("line did not parse: %s", line)
			}
			e.Handle(ev)
		}
		if _, ok := e.timers[spell+"@Gobaner"]; !ok || len(e.timers) != 1 {
			keys := make([]string, 0, len(e.timers))
			for k := range e.timers {
				keys = append(keys, k)
			}
			t.Fatalf("%s: want one %s@Gobaner timer, got %v", spell, spell, keys)
		}
	}
}
