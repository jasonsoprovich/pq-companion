package zeal

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// macroExport writes a small export: 21 worn rows named after their position,
// then the given extra rows.
func macroExport(t *testing.T, newFormat bool, extra ...string) []InventoryEntry {
	t.Helper()
	numbered := map[string]string{"Ear": "Ear", "Wrist": "Wrist", "Fingers": "Finger"}
	seen := map[string]int{}
	lines := []string{"Location\tName\tID\tCount\tSlots"}
	for i, w := range macroWornSlots {
		loc := w.location
		if base, ok := numbered[loc]; ok && newFormat {
			seen[loc]++
			loc = fmt.Sprintf("%s%d", base, seen[loc])
		}
		lines = append(lines, fmt.Sprintf("%s\tworn%d\t%d\t1\t0", loc, i, 100+i))
	}
	path := filepath.Join(t.TempDir(), "Test-Inventory.txt")
	if err := os.WriteFile(path, []byte(strings.Join(append(lines, extra...), "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	inv, err := ParseInventory(path, "Test")
	if err != nil {
		t.Fatal(err)
	}
	return inv.Entries
}

func TestMacroSlots(t *testing.T) {
	for _, newFormat := range []bool{false, true} {
		slots, known := MacroSlots(macroExport(t, newFormat,
			"General1\tBackpack\t17005\t1\t8",
			"General1-Slot1\tEmpty\t0\t0\t0",
			"General1:Slot8\tSpent Wand\t9\t0\t0",
			"General8\tEmpty\t0\t0\t0",
			"General-Coin\tCurrency\t0\t5\t0",
			"Bank1\tBackpack\t17005\t1\t8",
			"Bank1-Slot1\tBanked\t7\t1\t0",
			"Cursor\tHeld\t8\t1\t0",
		))
		if !known || len(slots) != 25 {
			t.Fatalf("newFormat=%v: known=%v, %d slots, want 25", newFormat, known, len(slots))
		}
		byLabel := map[string]MacroSlot{}
		for _, s := range slots {
			byLabel[s.Label] = s
		}
		for label, want := range map[string]struct {
			bag, slot int
			name      string
		}{
			"Left Ear": {0, 0, "worn0"}, "Head": {0, 1, "worn1"}, "Right Ear": {0, 3, "worn3"},
			"Back": {0, 7, "worn7"}, "Primary": {0, 12, "worn12"}, "Right Finger": {0, 15, "worn15"},
			"Chest": {0, 16, "worn16"}, "Ammo": {0, 20, "worn20"},
			"General 1": {0, 22, "Backpack"}, "General 8": {0, 29, "Empty"},
			"Bag 1 slot 1": {1, 1, "Empty"}, "Bag 1 slot 8": {1, 8, "Spent Wand"},
		} {
			got, ok := byLabel[label]
			if !ok || got.Bag != want.bag || got.Slot != want.slot || got.Entry.Name != want.name {
				t.Errorf("newFormat=%v %s = %+v, want %+v", newFormat, label, got, want)
			}
		}
		// Count keeps its floor of 1 for everyone else.
		if e := byLabel["Bag 1 slot 8"].Entry; e.RawCount != 0 || e.Count != 1 {
			t.Errorf("spent item raw=%d count=%d, want 0 and 1", e.RawCount, e.Count)
		}
	}
}

func TestMacroSlots_MalformedWornRows(t *testing.T) {
	entries := macroExport(t, false, "General1\tSword\t5\t1\t0")
	for name, bad := range map[string][]InventoryEntry{
		"row missing": append(append([]InventoryEntry{}, entries[:3]...), entries[4:]...),
		"row extra":   append([]InventoryEntry{entries[0]}, entries...),
		"none":        entries[21:],
	} {
		slots, known := MacroSlots(bad)
		if known || len(slots) != 1 || slots[0].Label != "General 1" {
			t.Errorf("%s: known=%v slots=%+v, want only General 1", name, known, slots)
		}
	}
}
