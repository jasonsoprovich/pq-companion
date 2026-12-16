package spelltimer

import "github.com/jasonsoprovich/pq-companion/backend/internal/db"

// clickBuffOverrideSecs is the flat duration the server gives a buff from one
// of these item clicks (EQMacEmu zone/spells.cpp SpellFinished, 2026-12-16
// patch): 600 ticks, replacing the formula duration and every AA or item
// duration focus.
const clickBuffOverrideSecs = 3600

// clickBuffOverrideItems maps each overridden click spell to the item that
// gets the flat hour. The server matches the item AND its click spell, since
// Haste, Grim Aura and Eagle Eye are also cast by other items or by players.
var clickBuffOverrideItems = map[int]int{
	2980: 28920, // Lunar Whispers: Twilight Shroud
	2978: 26604, // Koadic's Heightened Focus: Koadic's Robe of Heightened Focus
	3107: 28104, // Cry of Fire: Fervid Gloves of the Warder
	3713: 28661, // Maelin's Methodical Mind: Shawl of Eternal Forces
	346:  10580, // Grim Aura: Shrunken Goblin Skull Earring
	998:  27731, // Haste: Dark Cloak of the Sky
	2599: 8752,  // Eagle Eye: Carved Avian Mask
}

// clickBuffOverride returns the server's flat one-hour duration when the
// player cast spell and carries the item whose click gets it. The log never
// names the clicked item, so carrying it stands in: a player with the item
// is taken to have clicked it, even if their class could cast the spell or
// another item they carry has the same click.
func (e *Engine) clickBuffOverride(spell *db.Spell, castByMe bool) (float64, bool) {
	itemID, ok := clickBuffOverrideItems[spell.ID]
	if !ok || !castByMe || e.ownedItemsFn == nil {
		return 0, false
	}
	for _, id := range e.ownedItemsFn() {
		if id == itemID {
			return clickBuffOverrideSecs, true
		}
	}
	return 0, false
}
