package chatwindow

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
)

const oldCombatDef = `{"name":"Fights","enabled":true,` +
	`"sources":{"channels":["guild"],"other":true,"other_kinds":["system","combat"]},` +
	`"keep":[],"hide":[],"appearance":{"font_scale":1,"opacity":1,"layout":"tabs",` +
	`"channel_colors":{"other:combat":"#ff0000"},` +
	`"tabs":[{"id":"a","name":"Fights","sources":["other:combat","other:spells"]},` +
	`{"id":"b","name":"Guild","sources":["guild"]}]},"max_lines":0}`

func TestStoreUpgradesDoTKindOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "user.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = raw.Exec(`CREATE TABLE chat_windows (id TEXT PRIMARY KEY,
		sort_order INTEGER NOT NULL DEFAULT 0, def TEXT NOT NULL)`)
	if err == nil {
		_, err = raw.Exec(`INSERT INTO chat_windows (id, def) VALUES ('w1', ?)`, oldCombatDef)
	}
	raw.Close()
	if err != nil {
		t.Fatal(err)
	}

	st, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defs, err := st.Load()
	if err != nil || len(defs) != 1 {
		t.Fatalf("load: %v %d", err, len(defs))
	}
	d := defs[0]
	got := fmt.Sprintf("%v %v %v %s", d.Sources.OtherKinds, d.Appearance.Tabs[0].Sources,
		d.Appearance.Tabs[1].Sources, d.Appearance.ChannelColors["other:dots"])
	want := "[system combat dots] [other:combat other:dots other:spells] [guild] #ff0000"
	if got != want {
		t.Fatalf("upgraded: %s, want %s", got, want)
	}

	// The user unticks DoTs afterwards; reopening must not add it back.
	d.Sources.OtherKinds = []string{KindSystem, KindCombat}
	if err := st.Save(d, 0); err != nil {
		t.Fatal(err)
	}
	st.Close()
	st, err = OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	defs, _ = st.Load()
	if fmt.Sprint(defs[0].Sources.OtherKinds) != "[system combat]" {
		t.Fatalf("upgrade ran twice: %v", defs[0].Sources.OtherKinds)
	}
}

func TestShareV1UpgradesDoTKind(t *testing.T) {
	data := []byte(`{"format":"` + ShareFormat + `","version":1,"windows":[` + oldCombatDef + `]}`)
	defs, err := ParseShare(data)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(defs[0].Sources.OtherKinds) != "[system combat dots]" {
		t.Errorf("v1 share kinds %v", defs[0].Sources.OtherKinds)
	}
	data = []byte(`{"format":"` + ShareFormat + `","version":2,"windows":[` + oldCombatDef + `]}`)
	defs, err = ParseShare(data)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(defs[0].Sources.OtherKinds) != "[system combat]" {
		t.Errorf("v2 share kinds %v", defs[0].Sources.OtherKinds)
	}
}

func TestAllKindsStayAll(t *testing.T) {
	// A window that picked every kind is stored with no kinds (all), so it
	// gets DoTs with no upgrade.
	def := WindowDef{Name: "w", Sources: Sources{Other: true}}
	if addDoTKind(&def) || def.Sources.OtherKinds != nil {
		t.Errorf("all-kinds window changed: %v", def.Sources.OtherKinds)
	}
}

func TestAddAlertKind(t *testing.T) {
	def := WindowDef{
		Sources: Sources{Other: true, OtherKinds: []string{KindSystem, KindMisc}},
		Appearance: Appearance{
			ChannelColors: map[string]string{"other:misc": "#888888"},
			Tabs: []Tab{
				{ID: "a", Name: "Misc", Sources: []string{"other:combat", "other:misc"}},
				{ID: "b", Name: "Combat", Sources: []string{"other:combat"}},
			},
		},
	}
	if !addAlertKind(&def) {
		t.Fatal("no change")
	}
	got := fmt.Sprintf("%v %v %v %q", def.Sources.OtherKinds, def.Appearance.Tabs[0].Sources,
		def.Appearance.Tabs[1].Sources, def.Appearance.ChannelColors["other:alerts"])
	want := `[system misc alerts] [other:combat other:alerts other:misc] [other:combat] ""`
	if got != want {
		t.Fatalf("upgraded: %s, want %s", got, want)
	}
	if addAlertKind(&def) {
		t.Error("second run changed it")
	}

	// A window taking every kind (OtherKinds empty) gets them already.
	all := WindowDef{Sources: Sources{Other: true}}
	if addAlertKind(&all) || len(all.Sources.OtherKinds) != 0 {
		t.Errorf("all kinds: %v", all.Sources.OtherKinds)
	}
}
