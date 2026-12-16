package chatwindow

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

var linkNames = map[int]string{
	10037: "Diamond",
	10028: "Peridot",
	1746:  "Crown of Narandi",
	25981: "Ornate Greatblade",
	11162: "Naylie the Gnome Reporter Doll",
}

func linkLookup(id int) (string, bool) { n, ok := linkNames[id]; return n, ok }

// newLinkEngine is a test engine with item links on and one window that
// takes everything.
func newLinkEngine(t *testing.T) (*Engine, string, *time.Time) {
	t.Helper()
	e, _, now := newTestEngine(nil)
	e.SetItemNames(linkLookup)
	def := mustCreate(t, e, WindowDef{Name: "all", Sources: Sources{
		Other: true, AllNamed: true,
		Channels: []string{"guild", "raid", "tell", "say"},
	}})
	return e, def.ID, now
}

// shown lists the window's lines as "text [id@start ...]".
func shown(e *Engine, id string) []string {
	var out []string
	for _, l := range window(e, id).State.Lines {
		s := l.Text
		for _, k := range l.Links {
			s += fmt.Sprintf(" [%d@%d]", k.ItemID, k.Start)
		}
		out = append(out, s)
	}
	return out
}

func expect(t *testing.T, e *Engine, id string, want ...string) {
	t.Helper()
	if got := shown(e, id); !reflect.DeepEqual(got, want) {
		t.Fatalf("lines:\n got %q\nwant %q", got, want)
	}
}

func TestLinkPipeFirst(t *testing.T) {
	e, id, _ := newLinkEngine(t)
	e.AddPipeChat("Osui", "--Darkclaw has looted a 0010037Diamond.--")
	e.AddPipeChat("Osui", "Darkclaw tells the guild, 'ran 0010028Peridot and 0010037Diamond'")
	e.HandleLine(t0, "--Darkclaw has looted a Diamond.--")
	e.HandleLine(t0, "Darkclaw tells the guild, 'ran Peridot and Diamond'")
	expect(t, e, id,
		"--Darkclaw has looted a Diamond.-- [10037@24]",
		"Darkclaw tells the guild, 'ran Peridot and Diamond' [10028@4] [10037@16]")
}

func TestLinkOtherCharacterIgnored(t *testing.T) {
	e, id, _ := newLinkEngine(t)
	e.AddPipeChat("Alt", "--Darkclaw has looted a 0010037Diamond.--")
	e.HandleLine(t0, "--Darkclaw has looted a Diamond.--")
	expect(t, e, id, "--Darkclaw has looted a Diamond.--")
}

func TestLinkSameTextOtherChannelOrPeer(t *testing.T) {
	e, id, _ := newLinkEngine(t)
	e.AddPipeChat("Osui", "Bob tells the raid,  'Diamond'")
	e.AddPipeChat("Osui", "Bob tells the guild, '0010037Diamond'")
	e.AddPipeChat("Osui", "You told Amy, 'Diamond'")
	e.AddPipeChat("Osui", "You told Cal, '0010037Diamond'")
	e.HandleLine(t0, "Bob tells the guild, 'Diamond'")
	e.HandleLine(t0, "Bob tells the raid,  'Diamond'")
	e.HandleLine(t0, "You told Cal, 'Diamond'")
	e.HandleLine(t0, "You told Amy, 'Diamond'")
	expect(t, e, id,
		"Bob tells the guild, 'Diamond' [10037@0]",
		"Bob tells the raid, 'Diamond'",
		"You told Cal, 'Diamond' [10037@0]",
		"You told Amy, 'Diamond'")
}

func TestLinkUnlinkedDuplicateKeepsOrder(t *testing.T) {
	for _, order := range [][2]string{
		{"Bob says, 'Diamond'", "Bob says, '0010037Diamond'"},
		{"Bob says, '0010037Diamond'", "Bob says, 'Diamond'"},
	} {
		e, id, _ := newLinkEngine(t)
		e.AddPipeChat("Osui", order[0])
		e.AddPipeChat("Osui", order[1])
		e.HandleLine(t0, "Bob says, 'Diamond'")
		e.HandleLine(t0, "Bob says, 'Diamond'")
		got := shown(e, id)
		firstLinked := strings.Contains(order[0], "0010037")
		if strings.HasSuffix(got[0], "]") != firstLinked || strings.HasSuffix(got[1], "]") == firstLinked {
			t.Errorf("pipe %q: lines %q", order, got)
		}
	}
}

func TestLinkNamedChannelBySlot(t *testing.T) {
	e, id, _ := newLinkEngine(t)
	e.AddPipeChat("Osui", "Kario tells General:1, 'WTS 0001746Crown of Narandi  15k'")
	e.AddPipeChat("Osui", "You tell General:1, 'WTB 0010037Diamond'")
	// The abbreviated-log normalizer didn't know slot 1's name.
	e.HandleLine(t0, "Kario tells Channel1:1, 'WTS Crown of Narandi  15k'")
	e.HandleLine(t0, "You tell Channel1:1, 'WTB Diamond'")
	expect(t, e, id,
		"Kario tells Channel1, 'WTS Crown of Narandi  15k' [1746@4]",
		"You tell Channel1, 'WTB Diamond' [10037@4]")
}

func TestLinkHeldUntilPipeArrives(t *testing.T) {
	e, id, now := newLinkEngine(t)
	e.AddPipeChat("Osui", "Bob says, 'hi'") // pipe chat is live
	e.HandleLine(t0, "Bob says, 'hi'")
	e.HandleLine(t0, "--Darkclaw has looted a Diamond.--")
	e.HandleLine(t0, "Bob says, 'later'")
	expect(t, e, id, "Bob says, 'hi'")
	*now = now.Add(100 * time.Millisecond)
	e.AddPipeChat("Osui", "--Darkclaw has looted a 0010037Diamond.--")
	expect(t, e, id, "Bob says, 'hi'", "--Darkclaw has looted a Diamond.-- [10037@24]")
	// 'later' never gets a pipe line: released plain at its deadline.
	*now = now.Add(time.Second)
	e.drainHeld()
	expect(t, e, id, "Bob says, 'hi'", "--Darkclaw has looted a Diamond.-- [10037@24]", "Bob says, 'later'")
}

func TestLinkMatchedLineWaitsBehindHeldHead(t *testing.T) {
	e, id, now := newLinkEngine(t)
	e.AddPipeChat("Osui", "Bob says, '0010028Peridot'")
	e.HandleLine(t0, "Amy says, 'no pipe yet'")
	e.HandleLine(t0, "Bob says, 'Peridot'") // has its entry, but waits
	expect(t, e, id)
	*now = now.Add(400 * time.Millisecond)
	e.drainHeld()
	expect(t, e, id, "Amy says, 'no pipe yet'", "Bob says, 'Peridot' [10028@0]")
}

func TestLinkLatePipeAfterHoldConsumesOrphan(t *testing.T) {
	e, id, now := newLinkEngine(t)
	e.AddPipeChat("Osui", "Bob says, 'hi'")
	e.HandleLine(t0, "Bob says, 'Diamond'")
	*now = now.Add(400 * time.Millisecond)
	e.drainHeld()
	// A's pipe line shows up late: it must not link B.
	e.AddPipeChat("Osui", "Bob says, '0010037Diamond'")
	e.AddPipeChat("Osui", "Bob says, '0010028Peridot'")
	e.HandleLine(t0, "Bob says, 'Peridot'")
	expect(t, e, id, "Bob says, 'Diamond'", "Bob says, 'Peridot' [10028@0]")
}

func TestLinkPoisonAfterOrphanExpires(t *testing.T) {
	e, id, now := newLinkEngine(t)
	e.AddPipeChat("Osui", "Bob says, 'hi'")
	e.HandleLine(t0, "Bob says, 'Diamond'")
	*now = now.Add(20 * time.Second) // orphan A expires
	e.drainHeld()
	*now = now.Add(5 * time.Minute)
	e.AddPipeChat("Osui", "Bob says, '0010037Diamond'") // A, very late
	e.AddPipeChat("Osui", "Bob says, '0010037Diamond'") // B
	e.HandleLine(t0, "Bob says, 'Diamond'")
	expect(t, e, id, "Bob says, 'Diamond'", "Bob says, 'Diamond'")
	// A zone change clears the poison.
	e.ResyncLinks()
	e.AddPipeChat("Osui", "Bob says, '0010037Diamond'")
	e.HandleLine(t0, "Bob says, 'Diamond'")
	expect(t, e, id, "Bob says, 'Diamond'", "Bob says, 'Diamond'", "Bob says, 'Diamond' [10037@0]")
}

func TestLinkPoisonAfterPipeEntryExpires(t *testing.T) {
	e, id, now := newLinkEngine(t)
	e.AddPipeChat("Osui", "Bob says, '0010037Diamond'") // A's pipe line
	*now = now.Add(20 * time.Second)
	e.AddPipeChat("Osui", "Bob says, '0010028Diamond'") // unknown pair now
	e.HandleLine(t0, "Bob says, 'Diamond'")             // A, very late
	expect(t, e, id, "Bob says, 'Diamond'")
}

func TestLinkCapEvictionPoisons(t *testing.T) {
	e, id, _ := newLinkEngine(t)
	e.AddPipeChat("Osui", "Bob says, '0010037Diamond'")
	for i := 0; i < linkCap; i++ {
		e.AddPipeChat("Osui", fmt.Sprintf("Amy says, 'filler %d'", i))
	}
	e.AddPipeChat("Osui", "Bob says, '0010037Diamond'")
	e.HandleLine(t0, "Bob says, 'Diamond'")
	expect(t, e, id, "Bob says, 'Diamond'")
}

func TestLinkResyncOnCharacterAndReplay(t *testing.T) {
	e, id, _ := newLinkEngine(t)
	e.AddPipeChat("Osui", "--Darkclaw has looted a 0010037Diamond.--")
	e.SetReplaying(true)
	e.SetReplaying(false)
	e.HandleLine(t0, "--Darkclaw has looted a Diamond.--")
	if got := shown(e, id); len(got) != 1 || strings.Contains(got[0], "[") {
		t.Fatalf("after replay: %q", got)
	}
	e.AddPipeChat("Osui", "--Darkclaw has looted a 0010037Diamond.--")
	e.CharacterChanged("Osui")
	e.HandleLine(t0, "--Darkclaw has looted a Diamond.--")
	for _, s := range shown(e, id) {
		if strings.Contains(s, "[") {
			t.Fatalf("after character change: %q", shown(e, id))
		}
	}
}

func TestLinkNoPipeNoHold(t *testing.T) {
	e, id, _ := newLinkEngine(t)
	e.HandleLine(t0, "Bob says, 'Diamond'")
	expect(t, e, id, "Bob says, 'Diamond'")
}

func TestLinksOffSkipsPairingAndStrips(t *testing.T) {
	e, id, _ := newLinkEngine(t)
	w := window(e, id)
	w.Def.Appearance.NoItemLinks = true
	if _, err := e.Update(w.Def); err != nil {
		t.Fatal(err)
	}
	e.AddPipeChat("Osui", "Bob says, 'hi'") // pipe live
	e.AddPipeChat("Osui", "Bob says, '0010037Diamond'")
	// No hold: the unpaired line goes straight out, and links are stripped.
	e.HandleLine(t0, "Amy says, 'no pipe'")
	e.HandleLine(t0, "Bob says, 'Diamond'")
	expect(t, e, id, "Amy says, 'no pipe'", "Bob says, 'Diamond'")
}

// A line no window shows isn't held for its pipe line, so it can't hold up
// the shown lines behind it, and its late pipe line pairs as an orphan.
func TestLinkUnshownLineNotHeld(t *testing.T) {
	e, _, _ := newTestEngine(nil)
	e.SetItemNames(linkLookup)
	def := mustCreate(t, e, WindowDef{Name: "guild", Sources: Sources{
		Channels: []string{"guild"},
	}})
	e.AddPipeChat("Osui", "Bob tells the guild, 'hi'") // pipe chat is live
	e.HandleLine(t0, "Bob tells the guild, 'hi'")
	e.HandleLine(t0, "You slash a gnoll for 20 points of damage.")
	e.HandleLine(t0, "Bob tells the guild, 'again'")
	e.AddPipeChat("Osui", "Bob tells the guild, 'again'")
	if len(e.held) != 0 {
		t.Fatalf("held %d lines, want 0", len(e.held))
	}
	expect(t, e, def.ID, "Bob tells the guild, 'hi'", "Bob tells the guild, 'again'")
	// The combat line's pipe copy arrives late: it pairs with the orphan
	// instead of sitting in the buffer to poison the key later.
	e.AddPipeChat("Osui", "You slash a gnoll for 20 points of damage.")
	if len(e.links.pipe) != 0 {
		t.Fatalf("pipe buffer %d, want 0", len(e.links.pipe))
	}
}

// 12-14 PoFire/PoWater: the pipe sends others' melee as "X hits Y for 43"
// while the log adds " points of damage.". The pair must hold, or every hit
// poisons a key and holds up the lines behind it.
func TestLinkOthersMeleePairs(t *testing.T) {
	e, id, _ := newLinkEngine(t)
	e.AddPipeChat("Osui", "Darkclaw hits a flame lordling for 43")
	e.HandleLine(t0, "Darkclaw hits a flame lordling for 43 points of damage.")
	if len(e.held) != 0 || len(e.links.pipe) != 0 || len(e.links.orphans) != 0 {
		t.Fatalf("held %d pipe %d orphans %d, want all 0",
			len(e.held), len(e.links.pipe), len(e.links.orphans))
	}
	expect(t, e, id, "Darkclaw hits a flame lordling for 43 points of damage.")
}

// Space-padded link codes link; raid-macro codes wrapped around a target
// name pair without a link.
func TestLinkPaddedAndMacroCodes(t *testing.T) {
	e, id, _ := newLinkEngine(t)
	e.AddPipeChat("Osui", "Darkclaw tells the guild, 'Grats Hakammer on 025981 Ornate Greatblade, 3 bids'")
	e.AddPipeChat("Osui", "Hamfiend tells the raid, '<< ASSIST ME -- 011162 a jopal hunter  >>'")
	e.HandleLine(t0, "Darkclaw tells the guild, 'Grats Hakammer on Ornate Greatblade, 3 bids'")
	e.HandleLine(t0, "Hamfiend tells the raid, '<< ASSIST ME -- a jopal hunter  >>'")
	if len(e.links.poisoned) != 0 || len(e.links.pipe) != 0 {
		t.Fatalf("poisoned %d pipe %d, want 0", len(e.links.poisoned), len(e.links.pipe))
	}
	expect(t, e, id,
		"Darkclaw tells the guild, 'Grats Hakammer on Ornate Greatblade, 3 bids' [25981@18]",
		"Hamfiend tells the raid, '<< ASSIST ME -- a jopal hunter  >>'")
}

// Past poisonCap the oldest poison is forgotten; links keep working (they
// used to switch off for the rest of the zone).
func TestLinkPoisonCapKeepsLinking(t *testing.T) {
	e, id, now := newLinkEngine(t)
	for i := 0; i < poisonCap+10; i++ {
		e.links.poison(fmt.Sprintf("o|junk %d", i), "test")
	}
	if len(e.links.poisoned) != poisonCap || len(e.links.poisonOrder) != poisonCap {
		t.Fatalf("poisoned %d order %d, want %d",
			len(e.links.poisoned), len(e.links.poisonOrder), poisonCap)
	}
	if e.links.poisoned["o|junk 0"] || !e.links.poisoned[fmt.Sprintf("o|junk %d", poisonCap+9)] {
		t.Fatal("eviction should drop the oldest keys")
	}
	*now = now.Add(time.Second)
	e.AddPipeChat("Osui", "Bob says, '0010037Diamond'")
	e.HandleLine(t0, "Bob says, 'Diamond'")
	expect(t, e, id, "Bob says, 'Diamond' [10037@0]")
}
