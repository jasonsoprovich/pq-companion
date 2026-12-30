package db_test

import "testing"

func TestItemMacroInfo(t *testing.T) {
	d := openTestDB(t)
	var book, noEffect int
	if err := d.QueryRow(`SELECT id FROM items WHERE itemclass = 2 LIMIT 1`).Scan(&book); err != nil {
		t.Fatal(err)
	}
	if err := d.QueryRow(`SELECT id FROM items WHERE clicktype IN (1,3,4,5) AND clickeffect < 1 LIMIT 1`).Scan(&noEffect); err != nil {
		t.Fatal(err)
	}
	const (
		boots, rod, abuKar, flask = 2300, 3426, 11703, 13006
		wornOnly                  = 10895 // checked below only for its mask
	)
	got, err := d.ItemMacroInfo([]int{boots, rod, abuKar, flask, wornOnly, book, noEffect, 99999999})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got[99999999]; ok {
		t.Error("unknown item present")
	}
	if i := got[boots]; i.Click == "" || i.WornOnly || i.ClassOnly || !i.Swappable || i.Slots != 1<<19 {
		t.Errorf("Journeyman's Boots = %+v", i)
	}
	if got[rod].Click != "Mystical Transvergance" {
		t.Errorf("rod click = %q", got[rod].Click)
	}
	// A bag's own size isn't what it accepts.
	if i := got[abuKar]; i.Swappable || i.Click != "" || i.Size != 2 || i.BagSize != 4 {
		t.Errorf("Box of Abu-Kar = %+v", i)
	}
	if got[flask].Click != "" || got[noEffect].Click != "" {
		t.Error("drink or effect-less item reported clickable")
	}
	if got[book].Swappable {
		t.Error("book reported swappable")
	}
	if got[wornOnly].Slots != 1<<13 {
		t.Errorf("primary-only mask = %#x", got[wornOnly].Slots)
	}

	var mustEquip int
	if err := d.QueryRow(`SELECT i.id FROM items i JOIN spells_new s ON s.id = i.clickeffect
		WHERE i.clicktype = 4 AND i.itemclass = 0 AND i.stackable = 3 AND i.itemtype = 10 LIMIT 1`).Scan(&mustEquip); err != nil {
		t.Fatal(err)
	}
	if got, err = d.ItemMacroInfo([]int{mustEquip}); err != nil || !got[mustEquip].WornOnly || !got[mustEquip].ClassOnly {
		t.Errorf("must-equip click = %+v, %v", got[mustEquip], err)
	}
}

func TestListAvailableAAs_Activated(t *testing.T) {
	d := openTestDB(t)
	for _, tc := range []struct {
		class int // 1-based
		name  string
		id    int
		want  bool
	}{
		{9, "Escape", 102, true},
		{1, "Rampage", 109, true},
		{1, "Ambidexterity", 81, false},
		{13, "Turn Summoned", 66, true},
	} {
		aas, err := d.ListAvailableAAs(tc.class)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, a := range aas {
			if a.Name == tc.name {
				found = true
				if a.AAID != tc.id || a.Activated != tc.want {
					t.Errorf("%s = id %d activated %v, want %d %v", tc.name, a.AAID, a.Activated, tc.id, tc.want)
				}
			}
		}
		if !found {
			t.Errorf("%s not listed for class %d", tc.name, tc.class)
		}
	}
}
