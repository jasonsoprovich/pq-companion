package chatwindow

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateTabs(t *testing.T) {
	def := WindowDef{
		Name:    "w",
		Sources: Sources{Channels: []string{"guild", "say"}, AllNamed: true, Other: true},
		Appearance: Appearance{Layout: LayoutTabs, MoreQuiet: true, Tabs: []Tab{
			{ID: "social", Name: " Social ", Sources: []string{"Guild", "say", "guild", "NAMED:*", "Other:System", "General:1"}},
			{ID: "social", Name: "Dup id", Sources: []string{"guild"}, Color: "red"},
			{Name: "Empty", Sources: []string{"", "bad key!"}},
			{Name: "Combat", Sources: []string{"other:combat", "other:bogus"}, Quiet: true},
		}},
	}
	v, err := Validate(def)
	if err != nil {
		t.Fatal(err)
	}
	tabs := v.Appearance.Tabs
	if len(tabs) != 3 {
		t.Fatalf("tabs = %+v", tabs)
	}
	if tabs[0].Name != "Social" || strings.Join(tabs[0].Sources, ",") != "guild,say,named:*,other:system,general" {
		t.Errorf("social = %+v", tabs[0])
	}
	if tabs[1].ID == "social" || tabs[1].ID == "" || tabs[1].Color != "" {
		t.Errorf("dup tab = %+v", tabs[1])
	}
	if strings.Join(tabs[2].Sources, ",") != "other:combat,other" || !tabs[2].Quiet {
		t.Errorf("combat = %+v", tabs[2])
	}
	if !v.Appearance.MoreQuiet {
		t.Error("lost more_quiet")
	}

	// Tabs survive a switch to the combined layout.
	def.Appearance.Layout = LayoutCombined
	if v, err = Validate(def); err != nil || len(v.Appearance.Tabs) != 3 {
		t.Errorf("combined layout dropped tabs: %+v, %v", v.Appearance.Tabs, err)
	}

	// The wildcard is only a tab source: as a color key or rule channel it's
	// the plain named-channel key.
	v, err = Validate(WindowDef{Name: "w", Sources: Sources{AllNamed: true},
		Keep: []Rule{{Enabled: true, Channel: NamedWildcard}}})
	if err != nil || v.Keep[0].Channel != "named" {
		t.Errorf("rule channel = %q, %v", v.Keep[0].Channel, err)
	}

	for _, bad := range []Appearance{
		{Tabs: make([]Tab, MaxTabs+1)},
		{Tabs: []Tab{{Name: "", Sources: []string{"guild"}}}},
		{Tabs: []Tab{{Name: strings.Repeat("x", MaxTabNameLen+1), Sources: []string{"guild"}}}},
		{Tabs: []Tab{{Name: "x", Sources: make([]string, MaxTabSources+1)}}},
	} {
		if _, err := Validate(WindowDef{Name: "w", Sources: Sources{Channels: []string{"guild"}}, Appearance: bad}); err == nil {
			t.Errorf("accepted %d tabs", len(bad.Tabs))
		}
	}
}

func TestTabsSaveLoadAndShare(t *testing.T) {
	st, err := OpenStore(filepath.Join(t.TempDir(), "user.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	e := NewEngine(st, &fakeHub{}, nil, func() string { return "Osui" })
	tabs := []Tab{
		{Name: "Social", Sources: []string{"guild", NamedWildcard, "other:system"}, Color: "#123456"},
		{Name: "Combat", Sources: []string{"other:combat"}, Quiet: true},
	}
	_, err = e.Create(WindowDef{Name: "Chat", Enabled: true,
		Sources:    Sources{Channels: []string{"guild"}, AllNamed: true, Other: true, OtherKinds: []string{KindSystem, KindCombat}},
		Appearance: Appearance{Layout: LayoutTabs, Tabs: tabs, MoreQuiet: true}})
	if err != nil {
		t.Fatal(err)
	}

	check := func(where string, a Appearance, src Sources) {
		t.Helper()
		got := fmt.Sprintf("%v|%v", a.Tabs[0].Sources, a.Tabs[1].Sources)
		if got != "[guild named:* other:system]|[other:combat]" || !a.Tabs[1].Quiet || a.Tabs[0].Color != "#123456" || !a.MoreQuiet {
			t.Errorf("%s: tabs %+v more_quiet %v", where, a.Tabs, a.MoreQuiet)
		}
		if fmt.Sprint(src.OtherKinds) != "[system combat]" {
			t.Errorf("%s: other kinds %v", where, src.OtherKinds)
		}
	}

	e2 := NewEngine(st, &fakeHub{}, nil, func() string { return "Osui" })
	w := e2.State().Windows[0].Def
	check("reload", w.Appearance, w.Sources)

	sh, err := e2.Export(nil)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(sh)
	if err != nil {
		t.Fatal(err)
	}
	e3, _, _ := newTestEngine(nil)
	got, err := e3.Import(data)
	if err != nil || len(got) != 1 {
		t.Fatalf("import = %+v, %v", got, err)
	}
	check("share", got[0].Appearance, got[0].Sources)
}
