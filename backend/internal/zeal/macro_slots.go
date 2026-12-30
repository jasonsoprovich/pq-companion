package zeal

import (
	"fmt"
	"regexp"
	"strconv"
)

// Slot numbers as Zeal's /useitem and /swap take them (Zeal.cpp
// handle_useitem / handle_swap): with bag 0, 0-20 are the worn slots and
// 22-29 the eight general slots; 21 is a gap. With bag 1-8, slot 1-10 is a
// position inside that bag.
const (
	macroGeneralBase  = 21 // General N = 21 + N
	macroGeneralSlots = 8
)

// macroWornSlots lists the worn slots in Zeal's order, which is also the row
// order of its inventory export. location is the export's canonical name;
// the doubled slots share one, so only position tells left from right.
var macroWornSlots = []struct{ location, label string }{
	{"Ear", "Left Ear"}, {"Head", "Head"}, {"Face", "Face"},
	{"Ear", "Right Ear"}, {"Neck", "Neck"}, {"Shoulders", "Shoulders"},
	{"Arms", "Arms"}, {"Back", "Back"}, {"Wrist", "Left Wrist"},
	{"Wrist", "Right Wrist"}, {"Range", "Range"}, {"Hands", "Hands"},
	{"Primary", "Primary"}, {"Secondary", "Secondary"},
	{"Fingers", "Left Finger"}, {"Fingers", "Right Finger"},
	{"Chest", "Chest"}, {"Legs", "Legs"}, {"Feet", "Feet"},
	{"Waist", "Waist"}, {"Ammo", "Ammo"},
}

var (
	macroGeneralRe = regexp.MustCompile(`^General(\d+)$`)
	macroBagSlotRe = regexp.MustCompile(`^General(\d+)[:\-]Slot(\d+)$`)
)

// MacroSlot is one addressable inventory slot. Entry.ID is 0 when empty.
type MacroSlot struct {
	Label string
	Bag   int
	Slot  int
	Entry InventoryEntry
}

// MacroSlots numbers an inventory export's worn, general and bag slots the
// way Zeal's commands do. Bank, shared bank, cursor and coin rows are left
// out. wornKnown is false, and no worn slots are returned, when the worn rows
// aren't exactly the expected set in order: guessing would put a wrong slot
// number in someone's macro.
func MacroSlots(entries []InventoryEntry) (slots []MacroSlot, wornKnown bool) {
	wornNames := map[string]bool{}
	for _, w := range macroWornSlots {
		wornNames[w.location] = true
	}
	var worn, carried []MacroSlot
	wornKnown = true
	for _, e := range entries {
		if wornNames[e.Location] {
			i := len(worn)
			if i >= len(macroWornSlots) || macroWornSlots[i].location != e.Location {
				wornKnown = false
				continue
			}
			worn = append(worn, MacroSlot{Label: macroWornSlots[i].label, Slot: i, Entry: e})
			continue
		}
		if m := macroGeneralRe.FindStringSubmatch(e.Location); m != nil {
			if n, _ := strconv.Atoi(m[1]); n >= 1 && n <= macroGeneralSlots {
				carried = append(carried, MacroSlot{
					Label: fmt.Sprintf("General %d", n), Slot: macroGeneralBase + n, Entry: e,
				})
			}
			continue
		}
		if m := macroBagSlotRe.FindStringSubmatch(e.Location); m != nil {
			bag, _ := strconv.Atoi(m[1])
			slot, _ := strconv.Atoi(m[2])
			if bag >= 1 && bag <= macroGeneralSlots && slot >= 1 {
				carried = append(carried, MacroSlot{
					Label: fmt.Sprintf("Bag %d slot %d", bag, slot), Bag: bag, Slot: slot, Entry: e,
				})
			}
		}
	}
	if len(worn) != len(macroWornSlots) {
		wornKnown = false
	}
	if !wornKnown {
		worn = nil
	}
	return append(worn, carried...), wornKnown
}
