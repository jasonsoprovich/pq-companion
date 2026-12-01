package spelltimer

import (
	"testing"
	"time"

	"github.com/jasonsoprovich/pq-companion/backend/internal/db"
	"github.com/jasonsoprovich/pq-companion/backend/internal/logparser"
	"github.com/jasonsoprovich/pq-companion/backend/internal/ws"
)

// An AE mez on a pack of identical adds (Fascination on five "A Muck
// Mudlet"s, PoEarth 2026-11-30) lands on one shared row. The first mez break
// used to delete that row while four mudlets were still mezzed, so the timer
// flashed for a second and was gone. Each worn-off line (or kill) now takes
// one mudlet away; the row lasts until the last.
func TestAEMezSameNameKeepsRowUntilLastFade(t *testing.T) {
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
			SpellID: m.SpellID, SpellName: m.SpellName,
			CastOnYou: m.CastOnYou, CastOnOther: m.CastOnOther,
		})
	}
	logparser.SetCastIndex(logparser.NewCastIndex(idx))
	t.Cleanup(func() { logparser.SetCastIndex(nil) })

	e := NewEngine(ws.NewHub(), database,
		func() (string, string, int) { return "/eq", "Osui", -1 },
		func() string { return scopeCastByMe },
		func() (bool, int) { return true, -1 },
		nil, nil, nil, nil)
	at := time.Now().Truncate(time.Second)
	line := func(d time.Duration, msg string) {
		t.Helper()
		ev, ok := logparser.ParseLine("[" + at.Add(d).Format("Mon Jan 02 15:04:05 2006") + "] " + msg)
		if !ok {
			t.Fatalf("did not parse: %s", msg)
		}
		e.Handle(ev)
	}
	key := timerKey("Fascination", "A Muck Mudlet")

	line(0, "You begin casting Fascination.")
	for i := 0; i < 3; i++ {
		line(2*time.Second, "A Muck Mudlet has been fascinated.")
	}
	if got := e.timers[key]; got == nil || got.Instances != 3 {
		t.Fatalf("after 3 lands: %+v", got)
	}
	line(3*time.Second, "Your Fascination spell has worn off.")
	line(4*time.Second, "A Muck Mudlet has been slain by Narya!")
	if got := e.timers[key]; got == nil || got.Instances != 1 {
		t.Fatalf("after a break and a kill: %+v", got)
	}
	line(5*time.Second, "Your Fascination spell has worn off.")
	if got := e.timers[key]; got != nil {
		t.Fatalf("row survived its last mudlet: %+v", got)
	}

	// A recast well after the last land is a refresh, not another mob.
	line(10*time.Second, "A Muck Mudlet has been fascinated.")
	line(30*time.Second, "A Muck Mudlet has been fascinated.")
	if got := e.timers[key]; got == nil || got.Instances > 1 {
		t.Fatalf("refresh counted as a second mob: %+v", got)
	}
}
