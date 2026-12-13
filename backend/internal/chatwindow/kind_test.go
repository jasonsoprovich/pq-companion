package chatwindow

import (
	"fmt"
	"testing"
	"time"
)

func TestClassifyKind(t *testing.T) {
	cases := []struct {
		line string
		want string
	}{
		{"Welcome to EverQuest!", KindSystem},
		{"You have entered Plane of Tranquility.", KindSystem},
		{"MESSAGE OF THE DAY: Welcome to Project Quarm! The standard ruleset is currently in effect.", KindSystem},
		{"It will take you about 30 seconds to prepare your camp.", KindSystem},
		{"It will take about 25 more seconds to prepare your camp.", KindSystem},
		{"Autojoining channels...", KindSystem},
		{"Channels: 1=General(637),2=Lfg(660)", KindSystem},
		{"[AFK Kick] This zone has anti-AFK enforcement enabled. You will be kicked in 1 Hour.", KindSystem},
		{"You are encumbered!", KindSystem},
		{"You slash a gnoll for 150 points of damage.", KindCombat},
		{"A gnoll hits YOU for 20 points of damage.", KindCombat},
		{"You try to slash a gnoll, but miss!", KindCombat},
		{"You begin casting Mesmerization.", KindSpells},
		{"Your Mesmerization spell has worn off.", KindSpells},
		{"Your target resisted the Mesmerization spell.", KindSpells},
		{"Glepina begins to cast a spell.", KindSpells},
		{"Grimrose`s warder begins to cast a spell.", KindSpells},
		{"Sandrian's casting is interrupted!", KindSpells},
		{"a tribal gatherer's casting is interrupted!", KindSpells},
		{"Sandrian regains concentration and continues casting.", KindSpells},
		{"You regain your concentration and continue your casting.", KindSpells},
		{"Raconteur's song ends abruptly.", KindSpells},
		{"Sandrian lets loose a piercing blast.", KindSpells},
		{"Glepina performs an exceptional heal! (16500)", KindSpells},
		{"You perform an exceptional heal! (1200)", KindSpells},
		{"Your Maelin's Annual Concoction begins to glow.", KindSpells},
		{"Glepina begins to glow.", KindSpells},
		{"You gained raid experience (with a bonus)!!", KindSystem},
		{"You gain party experience!!", KindSystem},
		{"--You have looted a Crushbone Belt.--", KindLoot},
		{"--Rezplz has looted a Small Piece of Acrylia.--", KindLoot},
		{"You receive  1 gold and 1 copper as your split.", KindLoot},
		{"Kess - SHAKE IT OFF", KindMisc}, // no MOTD before it
		{"Something nobody has a pattern for.", KindMisc},
	}
	for _, tc := range cases {
		if got := classifyKind(tc.line); got != tc.want {
			t.Errorf("%q = %s, want %s", tc.line, got, tc.want)
		}
	}
}

func TestGuildMOTDFollowsMOTD(t *testing.T) {
	ms := t0.UnixMilli()
	cases := []struct {
		name  string
		gapMs int64
		char  string
		line  string
		want  string
	}{
		{"right after", 0, "Osui", "Kess - SHAKE IT OFF", KindSystem},
		{"within window", 2000, "Osui", "Kess - SHAKE IT OFF", KindSystem},
		{"too late", 5000, "Osui", "Kess - SHAKE IT OFF", KindMisc},
		{"other character", 0, "Bob", "Kess - SHAKE IT OFF", KindMisc},
		{"not the shape", 0, "Osui", "a gnoll - looks around", KindMisc},
	}
	for _, tc := range cases {
		kc := newKindClassifier()
		kc.classify(ms, "Osui", "MESSAGE OF THE DAY: hi")
		if got := kc.classify(ms+tc.gapMs, tc.char, tc.line); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}

	// Only the first line after the MOTD counts.
	kc := newKindClassifier()
	kc.classify(ms, "Osui", "MESSAGE OF THE DAY: hi")
	kc.classify(ms, "Osui", "Autojoining channels...")
	if got := kc.classify(ms, "Osui", "Kess - SHAKE IT OFF"); got != KindMisc {
		t.Errorf("second line after MOTD = %s", got)
	}

	// reset forgets a pending MOTD.
	kc.classify(ms, "Osui", "MESSAGE OF THE DAY: hi")
	kc.reset()
	if got := kc.classify(ms, "Osui", "Kess - SHAKE IT OFF"); got != KindMisc {
		t.Errorf("after reset = %s", got)
	}
}

func TestOtherKindsSources(t *testing.T) {
	cases := []struct {
		kinds []string
		line  string
		want  bool
	}{
		{nil, "You slash a gnoll for 150 points of damage.", true}, // saved before kinds
		{[]string{KindSystem}, "You have entered Nexus.", true},
		{[]string{KindSystem}, "You slash a gnoll for 150 points of damage.", false},
		{[]string{KindSystem, KindLoot}, "--You have looted a Crushbone Belt.--", true},
		{[]string{KindMisc}, "Something nobody has a pattern for.", true},
	}
	for _, tc := range cases {
		v, err := Validate(WindowDef{Name: "w", Sources: Sources{Other: true, OtherKinds: tc.kinds}})
		if err != nil {
			t.Fatal(err)
		}
		l := lineFromLog(t0, tc.line, "Osui", newKindClassifier())
		if got := compileWindow(v, "Osui").evaluate(&l).shown(); got != tc.want {
			t.Errorf("%v on %q = %v", tc.kinds, tc.line, got)
		}
	}
}

func TestValidateKeepsCategoryKeys(t *testing.T) {
	def := WindowDef{
		Name:    "w",
		Sources: Sources{Other: true, OtherKinds: []string{"SYSTEM", "bogus", "loot", "loot"}},
		Keep:    []Rule{{Enabled: true, Channel: "Other:System", Color: "#ffff00"}},
		Hide:    []Rule{{Enabled: true, Channel: "other:nope", Text: "x"}},
		Appearance: Appearance{ChannelColors: map[string]string{
			"other:system": "#ffff00", "other:bogus": "#00ff00",
		}},
	}
	v, err := Validate(def)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(v.Sources.OtherKinds); got != "[system loot]" {
		t.Errorf("other kinds = %s", got)
	}
	if v.Keep[0].Channel != "other:system" || v.Hide[0].Channel != ChannelOther {
		t.Errorf("rule channels = %q, %q", v.Keep[0].Channel, v.Hide[0].Channel)
	}
	c := v.Appearance.ChannelColors
	if c["other:system"] != "#ffff00" || c[ChannelOther] != "#00ff00" || len(c) != 2 {
		t.Errorf("colors = %v", c)
	}

	// Every kind picked collapses to "all".
	v, err = Validate(WindowDef{Name: "w", Sources: Sources{Other: true, OtherKinds: Kinds}})
	if err != nil || v.Sources.OtherKinds != nil {
		t.Errorf("all kinds = %v, %v", v.Sources.OtherKinds, err)
	}
}

func TestCategoryRules(t *testing.T) {
	v, err := Validate(WindowDef{
		Name:    "w",
		Sources: Sources{Other: true, Channels: []string{"guild"}},
		Keep:    []Rule{{Name: "motd", Enabled: true, Channel: "other:system", Text: "MESSAGE OF THE DAY", Color: "#ffff00"}},
		Hide:    []Rule{{Name: "camp", Enabled: true, Channel: ChannelOther, Text: "prepare your camp"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	cw := compileWindow(v, "Osui")
	cases := []struct {
		line string
		want string
		rule string
	}{
		{"MESSAGE OF THE DAY: Welcome to Project Quarm!", VerdictKept, "motd"},
		{"It will take about 5 more seconds to prepare your camp.", VerdictHidden, "camp"},
		// Scoped to a kind: a combat line with the same text isn't kept.
		{"You slash MESSAGE OF THE DAY for 1 point of damage.", VerdictShown, ""},
		// Scoped to other: chat never matches.
		{"Bob tells the guild, 'prepare your camp'", VerdictShown, ""},
	}
	for _, tc := range cases {
		l := lineFromLog(t0, tc.line, "Osui", newKindClassifier())
		got := cw.evaluate(&l)
		rule := ""
		if got.rule != nil {
			rule = got.rule.Name
		}
		if got.result != tc.want || rule != tc.rule {
			t.Errorf("%q = %s (%s), want %s (%s)", tc.line, got.result, rule, tc.want, tc.rule)
		}
	}
}

func TestLiveKindsAndReplayReset(t *testing.T) {
	e, _, _ := newTestEngine(nil)
	def := mustCreate(t, e, WindowDef{Name: "sys", Sources: Sources{Other: true, OtherKinds: []string{KindSystem}}})
	e.HandleLine(t0, "MESSAGE OF THE DAY: hi")
	e.SetReplaying(true) // replay must not see the live MOTD
	e.HandleLine(t0, "Kess - SHAKE IT OFF")
	if got := texts(e, def.ID); len(got) != 0 {
		t.Errorf("replay picked up live MOTD state: %v", got)
	}
	e.SetReplaying(false)
	e.HandleLine(t0, "MESSAGE OF THE DAY: hi")
	e.HandleLine(t0.Add(time.Second), "Kess - SHAKE IT OFF")
	w := window(e, def.ID)
	// The first MOTD comes back from before the replay.
	if n := len(w.State.Lines); n != 3 || w.State.Lines[2].Kind != KindSystem {
		t.Errorf("live lines = %+v", w.State.Lines)
	}
}

func TestTestLinesUsesPastedTimestamps(t *testing.T) {
	e, _, _ := newTestEngine(nil)
	def := WindowDef{Name: "sys", Sources: Sources{Other: true, OtherKinds: []string{KindSystem}}}
	res := e.TestLines(def, []string{
		"[Fri Apr 10 21:48:52 2026] MESSAGE OF THE DAY: hi",
		"[Fri Apr 10 21:58:52 2026] Kess - SHAKE IT OFF", // ten minutes later
	}, "Osui")
	if res.Steps[1].Verdict != VerdictFiltered {
		t.Errorf("late guild-MOTD-shaped line = %s", res.Steps[1].Verdict)
	}
	res = e.TestLines(def, []string{"MESSAGE OF THE DAY: hi", "Kess - SHAKE IT OFF"}, "Osui")
	if res.Steps[1].Verdict != VerdictShown {
		t.Errorf("guild MOTD without timestamps = %s", res.Steps[1].Verdict)
	}
}

func TestBucketsKeepChatThroughCombatFlood(t *testing.T) {
	e, _, _ := newTestEngine(nil)
	def := mustCreate(t, e, WindowDef{Name: "all", MaxLines: 5,
		Sources: Sources{Other: true, Channels: []string{"guild"}}})
	e.HandleLine(t0, "Bob tells the guild, 'hi'")
	e.HandleLine(t0, "Ann tells the guild, 'yo'")
	for i := 0; i < 50; i++ {
		e.HandleLine(t0, fmt.Sprintf("You slash a gnoll for %d points of damage.", i+1))
	}
	w := window(e, def.ID)
	chat, other := 0, 0
	for _, l := range w.State.Lines {
		if l.isChat() {
			chat++
		} else {
			other++
		}
	}
	if chat != 2 || other != 5 {
		t.Errorf("chat %d other %d, want 2 and 5", chat, other)
	}
	if last := w.State.Lines[len(w.State.Lines)-1].Text; last != "You slash a gnoll for 50 points of damage." {
		t.Errorf("newest line = %q", last)
	}

	// Re-filtering keeps both buckets too.
	def.Name = "all2"
	if _, err := e.Update(def); err != nil {
		t.Fatal(err)
	}
	if n := len(window(e, def.ID).State.Lines); n != 7 {
		t.Errorf("after refilter %d lines, want 7", n)
	}
}

func TestTrimBuckets(t *testing.T) {
	mk := func(spec string) []Line {
		var out []Line
		for i, c := range spec {
			ch := ChannelGuild
			if c == 'o' {
				ch = ChannelOther
			}
			out = append(out, Line{Seq: int64(i + 1), Channel: ch})
		}
		return out
	}
	seqs := func(ls []Line) string {
		s := ""
		for _, l := range ls {
			s += fmt.Sprint(l.Seq)
		}
		return s
	}
	cases := []struct {
		spec string
		max  int
		want string
	}{
		{"cco", 2, "123"},
		{"ccco", 2, "234"},
		{"coooc", 2, "1345"},
		{"ooocccc", 3, "123567"},
		{"oooocccc", 3, "234678"},
	}
	for _, tc := range cases {
		if got := seqs(trimBuckets(mk(tc.spec), tc.max)); got != tc.want {
			t.Errorf("%s max %d = %s, want %s", tc.spec, tc.max, got, tc.want)
		}
	}
}
