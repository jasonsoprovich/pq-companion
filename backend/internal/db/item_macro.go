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
	Swappable bool   // a common item: not a bag, not a book
	Slots     int    // worn-slot bitmask
	Classes   int
	Races     int
	Size      int // the item's own size
	BagSize   int // for a bag, the largest item size it accepts
}

// ItemMacroInfo looks the given items up in one query. Unknown ids are
// omitted. The click rules mirror Zeal's is_valid_item_to_use.
func (db *DB) ItemMacroInfo(ids []int) (map[int]ItemMacroInfo, error) {
	out := make(map[int]ItemMacroInfo, len(ids))
	if len(ids) == 0 {
		return out, nil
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
			case clickTypeMustEquip:
				info.Click, info.WornOnly = spell, true
			}
		}
		out[id] = info
	}
	return out, rows.Err()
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
