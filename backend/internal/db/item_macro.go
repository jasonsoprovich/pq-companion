package db

import (
	"fmt"
	"strings"
)

// Click types (items.clicktype) Zeal's /useitem accepts.
const (
	clickTypeClick      = 1
	clickTypeExpendable = 3
	clickTypeMustEquip  = 4
	clickTypeCanEquip   = 5
)

// ItemMacroInfo is what the macro command builder needs to know about an
// item: whether /useitem can click it and where /swap can put it.
type ItemMacroInfo struct {
	Icon      int
	Click     string // click spell name; "" when /useitem never accepts it
	WornOnly  bool   // the click works only while the item is worn
	ClassOnly bool   // the server refuses the click to classes not in Classes
	Swappable bool   // a common item: not a bag, not a book
	Slots     int    // worn-slot bitmask
	Classes   int
	Races     int
	Size      int // the item's own size
	BagSize   int // for a bag, the largest item size it accepts
}

// ItemMacroInfo looks the given items up in one query. Unknown ids are
// omitted. The click rules mirror Zeal's is_valid_item_to_use and the
// server's Mob::DoCastSpell checks (zone/spells.cpp).
func (db *DB) ItemMacroInfo(ids []int) (map[int]ItemMacroInfo, error) {
	out := make(map[int]ItemMacroInfo, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	fromBags, err := db.mustEquipClicksFromBags()
	if err != nil {
		return nil, err
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := db.Query(`
		SELECT i.id, i.icon, i.itemclass, i.itemtype, i.stackable, i.clicktype,
		       i.slots, i.classes, i.races, i.size, i.bagsize, COALESCE(s.name, '')
		FROM items i
		LEFT JOIN spells_new s ON i.clickeffect > 0 AND s.id = i.clickeffect
		WHERE i.id IN (`+strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("query item macro info: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var info ItemMacroInfo
		var id, itemClass, itemType, stackable, clickType int
		var spell string
		if err := rows.Scan(&id, &info.Icon, &itemClass, &itemType, &stackable, &clickType,
			&info.Slots, &info.Classes, &info.Races, &info.Size, &info.BagSize, &spell); err != nil {
			return nil, fmt.Errorf("scan item macro info: %w", err)
		}
		info.Swappable = itemClass == 0
		if info.Swappable && stackable >= 2 && clickableItemType(itemType) {
			switch clickType {
			case clickTypeClick, clickTypeExpendable, clickTypeCanEquip:
				info.Click = spell
				info.ClassOnly = clickType == clickTypeCanEquip
			case clickTypeMustEquip:
				info.Click, info.ClassOnly, info.WornOnly = spell, true, !fromBags
			}
		}
		out[id] = info
	}
	return out, rows.Err()
}

// mustEquipClicksFromBags reads Quarm's EnableMustEquipClickFromBags rule.
// When it's on, the server loads every must-equip clicky as a can-equip one,
// so those work from bags too. It has been off since it was added with the
// click-from-bags support (EQMacEmu #343, 2026-02-16). Ruleset 1 is the live
// one; a missing row counts as off, the answer that can't mislead anyone.
func (db *DB) mustEquipClicksFromBags() (bool, error) {
	var on bool
	err := db.QueryRow(`
		SELECT COALESCE((
			SELECT LOWER(rule_value) IN ('true', '1') FROM rule_values
			WHERE rule_name = 'Quarm:EnableMustEquipClickFromBags'
			ORDER BY ruleset_id = 1 DESC LIMIT 1), 0)`).Scan(&on)
	if err != nil {
		return false, fmt.Errorf("query must-equip click rule: %w", err)
	}
	return on, nil
}

// clickableItemType excludes the types the client refuses to click: food,
// drink, spell scrolls, alcohol and poison.
func clickableItemType(t int) bool {
	switch t {
	case 14, 15, 20, 38, 42:
		return false
	}
	return true
}
