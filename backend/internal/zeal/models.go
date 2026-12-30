// Package zeal handles Zeal export file parsing and watching.
// Zeal (https://github.com/iamclint/Zeal) is an EverQuest client plugin that
// exports inventory and spellbook data to text files on character logout.
package zeal

import "time"

// InventoryEntry is one row from a Zeal inventory export file.
// The file is tab-delimited with columns: Location, Name, ID, Count, Slots.
// Icon is not in the export — it's joined in by the API layer from the items DB.
type InventoryEntry struct {
	Location string `json:"location"` // e.g. "Head", "General1", "General1:Slot1"
	Name     string `json:"name"`
	ID       int    `json:"id"`
	Count    int    `json:"count"`
	Slots    int    `json:"slots"` // bag capacity; 0 for non-containers
	// RawCount is the count exactly as exported. Count turns 0 into 1, which
	// hides a charged item with no charges left.
	RawCount int `json:"-"`
	Icon     int `json:"icon,omitempty"`
	// MaxCharges is the item's full charge capacity, joined in by the API layer
	// for rechargeable click items only (clickeffect > 0, maxcharges > 1); 0/omitted
	// otherwise. When set, Count carries the item's current charge count, so the
	// "Rechargeable Items" view reads charges-remaining as Count / MaxCharges.
	MaxCharges int `json:"max_charges,omitempty"`
	// Price is the item's base vendor price in copper and Value the entry's
	// total (Price × Count for true stacks; charged items count once, since
	// their Count is charges), joined in by the API layer. Both are omitted
	// for items a merchant won't buy (no price, or NO DROP).
	Price int `json:"price,omitempty"`
	Value int `json:"value,omitempty"`
}

// Inventory is the full parsed state of a character's inventory export.
type Inventory struct {
	Character string `json:"character"`
	// CHA is the character's estimated Charisma (base + gear + AAs, capped;
	// no buffs), set by the API's all-inventories handler for the merchant
	// sell-price estimate. 0 when unknown (no character record).
	CHA        int              `json:"cha,omitempty"`
	ExportedAt time.Time        `json:"exported_at"`
	Entries    []InventoryEntry `json:"entries"`
}

// SpellbookEntry represents one known spell from a Zeal spellbook export.
type SpellbookEntry struct {
	SpellID int `json:"spell_id"`
}

// Spellbook is the full parsed state of a character's spellbook export.
type Spellbook struct {
	Character  string    `json:"character"`
	ExportedAt time.Time `json:"exported_at"`
	SpellIDs   []int     `json:"spell_ids"`
	// Names holds the spell names from exports that include a name column
	// (the modern /outputfile format: Index\tSpellId\tLevel\tName). Empty for
	// id-only or slot\tid exports. Consumers match a spell as "known" by id OR
	// name, so an owned spell still registers when the live-server spell id has
	// drifted from the bundled quarm.db id.
	Names []string `json:"names"`
}

// State is the combined in-memory snapshot held by the Watcher.
type State struct {
	Inventory *Inventory `json:"inventory"`
	Spellbook *Spellbook `json:"spellbook"`
}

// SpellsetSlotCount is the number of memorized-spell gem slots per spellset.
// Zeal writes keys 0..7 inside each [section] of <CharName>_spellsets.ini.
const SpellsetSlotCount = 8

// Spellset is one named in-game spell loadout (a section in the .ini).
// SpellIDs is always exactly SpellsetSlotCount entries; -1 indicates an empty gem.
type Spellset struct {
	Name     string `json:"name"`
	SpellIDs []int  `json:"spell_ids"`
}

// SpellsetFile is the full parsed contents of a <CharName>_spellsets.ini file.
type SpellsetFile struct {
	Character  string     `json:"character"`
	ExportedAt time.Time  `json:"exported_at"`
	Spellsets  []Spellset `json:"spellsets"`
}

// AllSpellsetsResponse is returned by GET /api/zeal/spellsets/all.
type AllSpellsetsResponse struct {
	Configured bool            `json:"configured"`
	Characters []*SpellsetFile `json:"characters"`
}

// BandolierSlotCount is the number of weapon slots per bandolier set. Zeal
// writes keys 0..3 inside each [section] of <CharName>_bandolier.ini, in the
// fixed order Primary, Secondary, Range, Ammo (see Zeal bandolier.h:
// BANDOLIER_SLOTS = {Primary 13, Secondary 14, Range 11, Ammo 21}).
const BandolierSlotCount = 4

// Bandolier slot indices. These are the INI key positions (0..3), NOT the EQ
// global inventory slot IDs.
const (
	BandolierPrimary   = 0
	BandolierSecondary = 1
	BandolierRange     = 2
	BandolierAmmo      = 3
)

// BandolierSet is one named weapon/instrument loadout (a section in the .ini).
// ItemIDs is always exactly BandolierSlotCount entries; 0 indicates an empty
// slot — Zeal writes 0 for "no item" and leaves that slot untouched on load.
type BandolierSet struct {
	Name    string `json:"name"`
	ItemIDs []int  `json:"item_ids"`
}

// BandolierFile is the full parsed contents of a <CharName>_bandolier.ini file.
type BandolierFile struct {
	Character  string         `json:"character"`
	ExportedAt time.Time      `json:"exported_at"`
	Sets       []BandolierSet `json:"sets"`
}

// AllBandoliersResponse is returned by GET /api/zeal/bandolier/all.
type AllBandoliersResponse struct {
	Configured bool             `json:"configured"`
	Characters []*BandolierFile `json:"characters"`
}

// In-game social/macro layout. The EQ client stores up to 120 macro buttons in
// the [Socials] section of <CharName>_pq.proj.ini: 10 pages × 12 buttons, each
// with a name, a color index, and up to 5 command lines.
const (
	MacroPageCount      = 10
	MacroButtonsPerPage = 12
	MacroLineCount      = 5
)

// MacroButton is one social/hotbutton macro. Page is 1..MacroPageCount and
// Button is 1..MacroButtonsPerPage. Lines is always exactly MacroLineCount
// entries, indexed by line number-1; "" indicates an unused line (positions are
// significant — an empty Line2 is preserved, not compacted away). Color is the
// raw EQ user-color palette index (resolved to RGB against eqclient.ini's
// [TextColors] by the UI), not an RGB value.
type MacroButton struct {
	Page   int      `json:"page"`
	Button int      `json:"button"`
	Name   string   `json:"name"`
	Color  int      `json:"color"`
	Lines  []string `json:"lines"`
}

// MacroFile is the parsed [Socials] section of a <CharName>_pq.proj.ini file.
// Only buttons that carry a name or at least one command line are included.
type MacroFile struct {
	Character  string        `json:"character"`
	ExportedAt time.Time     `json:"exported_at"`
	Buttons    []MacroButton `json:"buttons"`
	// Hash identifies the parsed buttons, so an editor can tell whether the
	// macros changed on disk. The file's mtime can't: the client rewrites the
	// file for its other settings, and a network share can report a stale one.
	Hash string `json:"hash"`
}

// AllMacrosResponse is returned by GET /api/zeal/macros/all.
type AllMacrosResponse struct {
	Configured bool         `json:"configured"`
	Characters []*MacroFile `json:"characters"`
}

// AllInventoriesResponse is returned by GET /api/zeal/all-inventories.
// Configured is false when the EQ path has not been set in config.
// SharedBank contains deduplicated entries from the most-recently-modified export file.
type AllInventoriesResponse struct {
	Configured bool             `json:"configured"`
	Characters []*Inventory     `json:"characters"`
	SharedBank []InventoryEntry `json:"shared_bank"`
}

// CharStats holds base (unmodified) character stats from the quarmy.txt header.
type CharStats struct {
	BaseSTR int `json:"base_str"`
	BaseSTA int `json:"base_sta"`
	BaseCHA int `json:"base_cha"`
	BaseDEX int `json:"base_dex"`
	BaseINT int `json:"base_int"`
	BaseAGI int `json:"base_agi"`
	BaseWIS int `json:"base_wis"`
}

// AAEntry is one purchased AA ability and its rank from the quarmy.txt AA section.
type AAEntry struct {
	ID   int `json:"id"`
	Rank int `json:"rank"`
}

// TradeskillEntry is one skill from the quarmy.txt "SkillID\tValue" section
// (added in Zeal 1.4.3). SkillID is the EQMacEmu SkillType id (55=Fishing,
// 57=Tinkering, 58=Research, …). Value is the raw server value: a real trained
// value is 0–250, but the server also exports the sentinels 254 and 255 for
// skills the character can never train (255 = class-locked, 254 = race-locked
// but flagged trainable, e.g. gnome-only Tinkering on a non-gnome). We store
// the raw value and let the display layer classify sentinels as "untrained".
type TradeskillEntry struct {
	SkillID int `json:"skill_id"`
	Value   int `json:"value"`
}

// QuarmyData is the parsed contents of a <CharName>-Quarmy.txt file.
// It contains character identity (level/class/race), stats, inventory, and AAs.
//
// Class and Race are the raw EQ 1-indexed IDs as written by Zeal:
//
//	Class: 1=Warrior … 14=Enchanter, 15=Beastlord
//	Race:  1=Human, 2=Barbarian, 3=Erudite, 4=Wood Elf, …
//
// Callers persisting to user.db must convert Class to the app's 0-indexed scheme.
type QuarmyData struct {
	Character   string            `json:"character"`
	ExportedAt  time.Time         `json:"exported_at"`
	Level       int               `json:"level"`
	Class       int               `json:"class"`
	Race        int               `json:"race"`
	Deity       int               `json:"deity"` // server deity id (201-216, 396 Agnostic), 0 if absent
	Stats       CharStats         `json:"stats"`
	Inventory   []InventoryEntry  `json:"inventory"`
	AAs         []AAEntry         `json:"aas"`
	Tradeskills []TradeskillEntry `json:"tradeskills"`
}
