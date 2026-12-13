package db

// Item represents a row from the items table.
// Fields cover stats, combat, effects, and metadata useful for the item explorer.
type Item struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Lore      string `json:"lore"`
	IDFile    string `json:"id_file"`
	ItemClass int    `json:"item_class"` // 0=common, 1=container, 2=book
	ItemType  int    `json:"item_type"`

	// Combat
	Damage   int `json:"damage"`
	Delay    int `json:"delay"`
	Range    int `json:"range"`
	AC       int `json:"ac"`
	BaneAmt  int `json:"bane_amt"`
	BaneBody int `json:"bane_body"`
	BaneRace int `json:"bane_race"`

	// Stats
	HP           int `json:"hp"`
	Mana         int `json:"mana"`
	Strength     int `json:"str"`
	Stamina      int `json:"sta"`
	Agility      int `json:"agi"`
	Dexterity    int `json:"dex"`
	Wisdom       int `json:"wis"`
	Intelligence int `json:"int"`
	Charisma     int `json:"cha"`

	// Resists
	MagicResist   int `json:"mr"`
	ColdResist    int `json:"cr"`
	DiseaseResist int `json:"dr"`
	FireResist    int `json:"fr"`
	PoisonResist  int `json:"pr"`

	// PoP-style "mod2" stats (Accuracy, Strikethrough, ...), flattened into
	// the item JSON.
	Mod2Stats

	// Flags
	Magic  int `json:"magic"`
	NoDrop int `json:"nodrop"`
	NoRent int `json:"norent"`
	Lore2  int `json:"lore_flag"` // lore flag (item is unique/lore)

	// Equipment
	Slots   int `json:"slots"`
	Classes int `json:"classes"`
	Races   int `json:"races"`
	Weight  int `json:"weight"`
	Size    int `json:"size"`

	// Levels
	RecLevel int `json:"rec_level"`
	ReqLevel int `json:"req_level"`

	// SkillModType/SkillModValue are the item's skill modifier: +Value% to
	// skill SkillModType (EQ skill id, e.g. 8 = Backstab) while worn. Only
	// the best mod per skill across worn gear applies (EQMacEmu
	// bonuses.cpp). Value 0 = no mod.
	SkillModType  int `json:"skill_mod_type"`
	SkillModValue int `json:"skill_mod_value"`

	// BardType/BardValue are the bard instrument modifier: songs of skill
	// BardType (23 Wind, 24 Stringed, 25 Brass, 26 Percussion, 50 Singing,
	// 51 All) scale by BardValue/10 while the item is equipped (34 = 3.4x).
	// BardValue 0 = not an instrument. See instrument_mod.go.
	BardType  int `json:"bard_type"`
	BardValue int `json:"bard_value"`

	// Effects
	ClickEffect int    `json:"click_effect"`
	ClickName   string `json:"click_name"`
	ProcEffect  int    `json:"proc_effect"`
	ProcName    string `json:"proc_name"`
	WornEffect  int    `json:"worn_effect"`
	WornName    string `json:"worn_name"`
	WornLevel   int    `json:"worn_level"` // raw scaling input for the worn spell effect
	FocusEffect int    `json:"focus_effect"`
	FocusName   string `json:"focus_name"`

	// ScrollEffect is the spell a scroll/tome teaches (items.scrolleffect;
	// 0 for non-scrolls). Covers spells, songs, ancients, and discipline tomes.
	ScrollEffect int    `json:"scroll_effect"`
	ScrollName   string `json:"scroll_name"`

	// MaxCharges is the limited-use charge count for click items. EQ uses -1
	// (and occasionally 0) as a sentinel for unlimited/permanent clickies; a
	// positive value means genuinely limited charges (e.g. Puppet Strings=10).
	MaxCharges int `json:"max_charges"`

	// Derived (set by GetItem when applicable, omitted otherwise): effective worn
	// haste % for items whose worn effect is a SPA 11/119 haste spell. Computed
	// by applying the spell's formula to WornLevel, then subtracting the +100
	// encoding. See ComputeWornHastePct.
	WornHastePct int `json:"worn_haste_pct,omitempty"`

	// Container
	BagSize  int `json:"bag_size"`
	BagSlots int `json:"bag_slots"`
	BagType  int `json:"bag_type"`

	// Stack
	Stackable int `json:"stackable"`
	StackSize int `json:"stack_size"`

	Price     int `json:"price"`
	Icon      int `json:"icon"`
	MinStatus int `json:"min_status"`

	// Duplicate-name collapse (set by GetItem, omitted in list views). The
	// dump ships several rows per item name; lists show only the canonical
	// one. VariantIDs lists the other rows that share this name (hidden from
	// lists but fetchable by id). CanonicalID points back to the "main" row
	// when this item is itself a variant; 0 when this is the canonical row.
	VariantIDs  []int `json:"variant_ids,omitempty"`
	CanonicalID int   `json:"canonical_id,omitempty"`
}

// Mod2Stats are the PoP-style "mod2" item stats Project Quarm added on
// 2026-11-23 (EQMacEmu PR #500, items.strikethrough ... damageshield). The
// server sums them across worn gear, caps each total (Mod2Caps), and applies
// them on top of any AA or spell bonus of the same kind:
//   - Strikethrough, StunResist, SpellShield, Shielding: percent chances or
//     reductions (Spell Shield: direct-damage spells only; Shielding: the
//     attacker's melee damage bonus only).
//   - Accuracy, Avoidance: flat to-hit / avoidance (Avoidance counts in the
//     melee hit roll but not in the displayed AC).
//   - CombatEffects: weapon proc chance bonus, tenths of a percent.
//   - DamageShield: adds to a damage shield spell already on you; it never
//     creates one by itself.
type Mod2Stats struct {
	Accuracy      int `json:"accuracy"`
	Avoidance     int `json:"avoidance"`
	Strikethrough int `json:"strikethrough"`
	StunResist    int `json:"stun_resist"`
	CombatEffects int `json:"combat_effects"`
	SpellShield   int `json:"spell_shield"`
	Shielding     int `json:"shielding"`
	DamageShield  int `json:"damage_shield"`
}

// Mod2Caps are the server's per-character totals caps for item mod2 stats
// (RuleI Character:Item*Cap defaults in EQMacEmu common/ruletypes.h).
var Mod2Caps = Mod2Stats{
	Accuracy: 150, Avoidance: 100, Strikethrough: 35, StunResist: 35,
	CombatEffects: 100, SpellShield: 35, Shielding: 35, DamageShield: 30,
}

// Add sums o into m.
func (m *Mod2Stats) Add(o Mod2Stats) {
	m.Accuracy += o.Accuracy
	m.Avoidance += o.Avoidance
	m.Strikethrough += o.Strikethrough
	m.StunResist += o.StunResist
	m.CombatEffects += o.CombatEffects
	m.SpellShield += o.SpellShield
	m.Shielding += o.Shielding
	m.DamageShield += o.DamageShield
}

// Capped returns m with each total clamped to Mod2Caps, as
// Client::CalcItemBonuses does once after summing every worn item.
func (m Mod2Stats) Capped() Mod2Stats {
	c := func(v, limit int) int {
		if v > limit {
			return limit
		}
		return v
	}
	k := Mod2Caps
	return Mod2Stats{
		Accuracy:      c(m.Accuracy, k.Accuracy),
		Avoidance:     c(m.Avoidance, k.Avoidance),
		Strikethrough: c(m.Strikethrough, k.Strikethrough),
		StunResist:    c(m.StunResist, k.StunResist),
		CombatEffects: c(m.CombatEffects, k.CombatEffects),
		SpellShield:   c(m.SpellShield, k.SpellShield),
		Shielding:     c(m.Shielding, k.Shielding),
		DamageShield:  c(m.DamageShield, k.DamageShield),
	}
}

// InstrumentFilterAny is the ItemFilter.BardType value matching every item
// with an instrument modifier, regardless of type.
const InstrumentFilterAny = -1

// ItemFilter holds filter parameters for SearchItems.
// Zero values mean "no filter" for all fields except ItemType, where -1 means "any".
type ItemFilter struct {
	Query    string
	BaneBody int
	Race     int // single race bit (1=Human, 2=Barbarian, …); 0=any
	Class    int // single class bit (1=Warrior, 2=Cleric, …); 0=any
	MinLevel int // 0=no minimum
	MaxLevel int // 0=no maximum
	Slot     int // slot bitmask; 0=any slot
	ItemType int // -1=any, 0=1H Slashing, 10=Armor, …
	// HideNoDrop excludes NO DROP items (items.nodrop = 0) — for finding
	// gear that can be handed to a charmed pet or traded to an alt.
	HideNoDrop bool
	// BardType filters to instrument-mod items: 0 = no filter,
	// InstrumentFilterAny = any instrument mod, otherwise an items.bardtype
	// code. Any non-zero value sorts results by modifier, highest first.
	BardType int
	MinSTR   int
	MinSTA   int
	MinAGI   int
	MinDEX   int
	MinWIS   int
	MinINT   int
	MinCHA   int
	MinHP    int
	MinMana  int
	MinAC    int
	MinMR    int
	MinCR    int
	MinDR    int
	MinFR    int
	MinPR    int
	Limit    int
	Offset   int
}

// NPC represents a row from the npc_types table.
type NPC struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	LastName string `json:"last_name"`
	Level    int    `json:"level"`
	MaxLevel int    `json:"max_level"`
	Race     int    `json:"race"`
	RaceName string `json:"race_name"`
	Class    int    `json:"class"`
	BodyType int    `json:"body_type"`

	HP          int `json:"hp"`
	Mana        int `json:"mana"`
	MinDmg      int `json:"min_dmg"`
	MaxDmg      int `json:"max_dmg"`
	AttackCount int `json:"attack_count"`

	// Resists / stats
	MR  int `json:"mr"`
	CR  int `json:"cr"`
	DR  int `json:"dr"`
	FR  int `json:"fr"`
	PR  int `json:"pr"`
	AC  int `json:"ac"`
	STR int `json:"str"`
	STA int `json:"sta"`
	DEX int `json:"dex"`
	AGI int `json:"agi"`
	INT int `json:"int"`
	WIS int `json:"wis"`
	CHA int `json:"cha"`

	// Behavior
	AggroRadius int `json:"aggro_radius"`
	// AssistRadius is how far this NPC will respond to a nearby faction
	// member calling for help. Sparsely populated in the Quarm DB (~10% of
	// rows) — when 0 the server falls back to the aggro radius.
	AssistRadius int `json:"assist_radius"`
	// AttackDelay is the base melee swing timer in tenths of a second
	// (18 = 1.8s per swing); lower is faster. Double attack, dual wield and
	// haste are applied on top at runtime and not reflected here.
	AttackDelay int     `json:"attack_delay"`
	RunSpeed    float64 `json:"run_speed"`
	Size        float64 `json:"size"`
	RaidTarget  int     `json:"raid_target"`
	RareSpawn   int     `json:"rare_spawn"`

	// Links
	LootTableID  int `json:"loottable_id"`
	MerchantID   int `json:"merchant_id"`
	NPCSpellsID  int `json:"npc_spells_id"`
	NPCFactionID int `json:"npc_faction_id"`

	// Raw special abilities string; parsed separately via ParseSpecialAbilities.
	SpecialAbilities string `json:"special_abilities"`

	// Dedicated invis-detection columns. The special_abilities string covers
	// codes 26/28 for the same concept but is only set on a tiny fraction of
	// NPCs — the columns below are the authoritative source.
	SeeInvis       int `json:"see_invis"`
	SeeInvisUndead int `json:"see_invis_undead"`

	// SlowMitigation is the percent by which slow spells are weakened on this
	// NPC (0-99).
	SlowMitigation int `json:"slow_mitigation"`

	SpellScale float64 `json:"spell_scale"`
	HealScale  float64 `json:"heal_scale"`
	ExpPct     int     `json:"exp_pct"`

	// Zones the NPC appears in. Filled only by the NPC search and detail
	// endpoints (via NPCZones), not by every NPC lookup.
	Zones []NPCZone `json:"zones,omitempty"`
}

// SpawnPoint is one (spawngroup, world position) slot at which an NPC variant
// can appear. Used by the overlay's variant disambiguation: a target sitting
// near a known spawn point is almost certainly that variant.
type SpawnPoint struct {
	SpawngroupID int     `json:"spawngroup_id"`
	X            float64 `json:"x"`
	Y            float64 `json:"y"`
	Z            float64 `json:"z"`
}

// NPCVariant pairs an NPC record with its spawn points in a specific zone.
// Returned by GetNPCVariantsByNameInZone; consumers use SpawnPoints to pick
// the variant nearest the player when multiple NPCs share a name.
type NPCVariant struct {
	NPC         NPC          `json:"npc"`
	SpawnPoints []SpawnPoint `json:"spawn_points,omitempty"`
	// Texture and Gender are npc_types.texture/gender, filled by the overlay
	// (GetVariantTraits) for matching against the live target's appearance.
	Texture int `json:"-"`
	Gender  int `json:"-"`
	// ScriptSpawned marks a row with no spawn2 placement that joined the
	// candidate set as a quest-script spawn (an override or a shell's real
	// body), so it has no coordinates to position-filter by.
	ScriptSpawned bool `json:"-"`
}

// FactionHit represents a single faction's standing change when an NPC is killed.
type FactionHit struct {
	FactionID   int    `json:"faction_id"`
	FactionName string `json:"faction_name"`
	Value       int    `json:"value"`
}

// NPCFaction holds the resolved faction info for an NPC.
type NPCFaction struct {
	PrimaryFactionID   int          `json:"primary_faction_id"`
	PrimaryFactionName string       `json:"primary_faction_name"`
	Hits               []FactionHit `json:"hits"`
}

// Faction is a row from faction_list — one of the ~2100 named factions NPCs
// can be tied to. Used by the faction wishlist picker.
type Faction struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Spell represents a row from the spells_new table.
// Effect slots are stored as parallel slices for convenience.
type Spell struct {
	ID   int    `json:"id"`
	Name string `json:"name"`

	// Text
	YouCast     string `json:"you_cast"`
	OtherCasts  string `json:"other_casts"`
	CastOnYou   string `json:"cast_on_you"`
	CastOnOther string `json:"cast_on_other"`
	SpellFades  string `json:"spell_fades"`

	// Timing (milliseconds)
	CastTime     int `json:"cast_time"`
	RecoveryTime int `json:"recovery_time"`
	RecastTime   int `json:"recast_time"`

	// Duration
	BuffDuration        int `json:"buff_duration"`
	BuffDurationFormula int `json:"buff_duration_formula"`
	// ShortBuffBox marks spells that sit in the short buff (song) window.
	ShortBuffBox int `json:"short_buff_box"`

	Mana       int `json:"mana"`
	Range      int `json:"range"`
	AoERange   int `json:"aoe_range"`
	TargetType int `json:"target_type"`
	ResistType int `json:"resist_type"`
	Skill      int `json:"skill"`

	// Resist-check inputs (spells_new). ResistDiff is the spell's resist
	// adjust (negative = easier to land). NoPartialResist marks binary
	// land-or-resist spells (mez/root/charm/snare). ResistPerLevel/ResistCap
	// scale resist with target level. AEDuration is used to classify rain
	// spells. See internal/resist for the landing-chance computation.
	ResistDiff      int `json:"resist_diff"`
	NoPartialResist int `json:"no_partial_resist"`
	ResistPerLevel  int `json:"resist_per_level"`
	ResistCap       int `json:"resist_cap"`
	AEDuration      int `json:"ae_duration"`

	// Effect slots (12 slots each)
	EffectIDs         [12]int `json:"effect_ids"`
	EffectBaseValues  [12]int `json:"effect_base_values"`
	EffectLimitValues [12]int `json:"effect_limit_values"`
	EffectMaxValues   [12]int `json:"effect_max_values"`
	EffectFormulas    [12]int `json:"effect_formulas"`

	// Class levels (15 classes; 255 = cannot cast)
	ClassLevels [15]int `json:"class_levels"`

	Icon    int `json:"icon"`
	NewIcon int `json:"new_icon"`

	IsDiscipline int `json:"is_discipline"`
	Suspendable  int `json:"suspendable"`
	NoDispell    int `json:"no_dispell"`
	ZoneType     int `json:"zone_type"`

	// GoodEffect comes from spells_new.goodEffect: 1 = beneficial buff,
	// 0 = detrimental. Used to classify timer category for spells whose
	// target type doesn't disambiguate (e.g. single-target friendly buffs).
	GoodEffect int `json:"good_effect"`

	// Duplicate-name collapse (set by GetSpell, omitted in list views).
	// See the matching fields on Item.
	VariantIDs  []int `json:"variant_ids,omitempty"`
	CanonicalID int   `json:"canonical_id,omitempty"`
}

// SpellItemRef is a slim item reference used in spell cross-reference queries.
type SpellItemRef struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Icon       int    `json:"icon,omitempty"`
	EffectType string `json:"effect_type,omitempty"` // "click", "worn", "proc", "focus", or "" for scroll
}

// SpellCrossRefs holds items that reference a spell, grouped by relationship type.
type SpellCrossRefs struct {
	ScrollItems []SpellItemRef   `json:"scroll_items"` // items that teach this spell
	EffectItems []SpellItemRef   `json:"effect_items"` // items with this spell as click/worn/proc/focus
	Components  []SpellComponent `json:"components"`   // reagents/focus items needed to cast
}

// SpellComponent is one item a spell needs at cast time, from spells_new's
// components1-4 / component_counts1-4 / NoexpendReagent1-4 columns.
//
// Kind follows EQMacEmu's Mob::HasSpellReagent / HasSongInstrument:
//   - "consumed":   components slot, Count of them used up per cast
//   - "required":   NoexpendReagent slot, must be carried but is not consumed
//   - "pet_focus":  NoexpendReagent pet focus item (e.g. Shovel of Ponz); the
//     server skips the check, so it's optional and only boosts the pet
//   - "instrument": bard song; any instrument of the item's type works
type SpellComponent struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Icon  int    `json:"icon,omitempty"`
	Count int    `json:"count"`
	Kind  string `json:"kind"`
}

// Zone represents a row from the zone table.
type Zone struct {
	ID           int     `json:"id"`
	ShortName    string  `json:"short_name"`
	LongName     string  `json:"long_name"`
	FileName     string  `json:"file_name"`
	ZoneIDNumber int     `json:"zone_id_number"`
	SafeX        float64 `json:"safe_x"`
	SafeY        float64 `json:"safe_y"`
	SafeZ        float64 `json:"safe_z"`
	MinLevel     int     `json:"min_level"`
	Note         string  `json:"note"`
	// FlagNeeded is zone.flag_needed: non-empty when the server requires a
	// zone flag to enter (the value is just the zone's own short name, so it
	// carries no description — see popflag.ZoneAccess for the steps).
	FlagNeeded  string         `json:"flag_needed"`
	Outdoor     int            `json:"outdoor"`
	Hotzone     int            `json:"hotzone"`
	CanLevitate int            `json:"can_levitate"`
	CanBind     int            `json:"can_bind"`
	ExpMod      float64        `json:"exp_mod"`
	Expansion   int            `json:"expansion"`
	NPCLevelMin int            `json:"npc_level_min"`
	NPCLevelMax int            `json:"npc_level_max"`
	PullLimit   int            `json:"pull_limit"`
	Graveyard   *ZoneGraveyard `json:"graveyard,omitempty"`
}

// ZoneGraveyard describes where a player's corpse pops out when the
// graveyard timer expires. Only set on zones that have a graveyard
// configured (zone.graveyard_id > 0).
type ZoneGraveyard struct {
	ZoneID       int     `json:"zone_id"`    // destination zone DB id (for navigation)
	ShortName    string  `json:"short_name"` // destination short_name
	LongName     string  `json:"long_name"`  // destination long_name
	X            float64 `json:"x"`
	Y            float64 `json:"y"`
	Z            float64 `json:"z"`
	TimerMinutes int     `json:"timer_minutes"`
}

// LootDropItem is one item within a loot drop entry.
type LootDropItem struct {
	ItemID     int     `json:"item_id"`
	ItemName   string  `json:"item_name"`
	ItemIcon   int     `json:"item_icon,omitempty"`
	Chance     float64 `json:"chance"`
	Multiplier int     `json:"multiplier"`
	// MoldProducts is set when the item is a PoP armor mold: the class items
	// it combines into, so a loot table can show what the mold is for.
	MoldProducts []MoldProductRef `json:"mold_products,omitempty"`
}

// LootDrop is one loot drop group within a loottable entry.
type LootDrop struct {
	ID          int            `json:"id"`
	Name        string         `json:"name"`
	Multiplier  int            `json:"multiplier"`
	Probability int            `json:"probability"`
	Items       []LootDropItem `json:"items"`
}

// NPCLootTable holds the resolved loot table for an NPC.
type NPCLootTable struct {
	ID            int        `json:"id"`
	Name          string     `json:"name"`
	Drops         []LootDrop `json:"drops"`
	ZoneWideDrops []LootDrop `json:"zone_wide_drops,omitempty"`
	ZoneWideLabel string     `json:"zone_wide_label,omitempty"`
}

// ItemSourceNPC is a minimal NPC record used in item source listings.
type ItemSourceNPC struct {
	ID            int     `json:"id"`
	Name          string  `json:"name"`
	ZoneName      string  `json:"zone_name"`
	ZoneShortName string  `json:"zone_short_name"`
	DropRate      float64 `json:"drop_rate,omitempty"`
	// MinLooterLevel is the minimum character level required to loot the item
	// off this NPC (lootdrop_entries.min_looter_level), 0 = no restriction.
	// Drop sources only — merchant listings never set this.
	MinLooterLevel int `json:"min_looter_level,omitempty"`
	// Scripted is true when this row comes from scriptedLootByNPC — a quest
	// Lua script grants the item directly (NPC:AddItem), with no
	// loottable_entries/lootdrop_entries row backing it at all, so DropRate
	// here is the script's own chance rather than a DB-derived rate. See
	// internal/db/scripted_loot.go.
	Scripted bool `json:"scripted,omitempty"`
	// Zones lists every zone the NPC appears in; ZoneName/ZoneShortName
	// above are the first of these, kept for single-zone consumers.
	Zones []NPCZone `json:"zones,omitempty"`
}

// ItemForageZone is a zone where an item can be obtained via the Forage skill.
type ItemForageZone struct {
	ZoneShortName string `json:"zone_short_name"`
	ZoneName      string `json:"zone_name"`
	Chance        int    `json:"chance"`
}

// ItemGroundSpawnZone is a zone where an item spawns as a ground item.
type ItemGroundSpawnZone struct {
	ZoneShortName string `json:"zone_short_name"`
	ZoneName      string `json:"zone_name"`
	Name          string `json:"name"`
	MaxAllowed    int    `json:"max_allowed"`
	RespawnTimer  int    `json:"respawn_timer"`
}

// ItemTradeskillEntry is a tradeskill recipe that involves an item as a product or ingredient.
type ItemTradeskillEntry struct {
	RecipeID   int    `json:"recipe_id"`
	RecipeName string `json:"recipe_name"`
	Tradeskill int    `json:"tradeskill"`
	Trivial    int    `json:"trivial"`
	Role       string `json:"role"`  // "product" or "ingredient"
	Count      int    `json:"count"` // successcount or componentcount
}

// ItemSources holds the ways to obtain a given item.
type ItemSources struct {
	Drops        []ItemSourceNPC       `json:"drops"`
	Merchants    []ItemSourceNPC       `json:"merchants"`
	ForageZones  []ItemForageZone      `json:"forage_zones"`
	GroundSpawns []ItemGroundSpawnZone `json:"ground_spawns"`
	Tradeskills  []ItemTradeskillEntry `json:"tradeskills"`
	// MoldProducts lists the class items a PoP armor mold combines into (only
	// set for molds); MadeFromMold is the mold a class item is made from.
	MoldProducts []MoldProduct `json:"mold_products,omitempty"`
	MadeFromMold *MoldRef      `json:"made_from_mold,omitempty"`
}

// SpellVendorOption is one place a spell's scroll can be purchased: a vendor
// NPC and the zone it spawns in. A single spell may have many of these (across
// zones and vendors); the shopping-route optimizer consumes the full set.
type SpellVendorOption struct {
	SpellID    int     `json:"spell_id"`
	SpellName  string  `json:"spell_name"`
	ZoneShort  string  `json:"zone_short"`
	ZoneName   string  `json:"zone_name"`
	VendorID   int     `json:"vendor_id"`
	VendorName string  `json:"vendor_name"`
	Price      int     `json:"price"` // base scroll price in copper (approximate)
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
}

// ItemVendorOption is one place an item can be purchased directly (not via a
// scroll — see SpellVendorOption for that): a vendor NPC and the zone it
// spawns in. Mirrors SpellVendorOption's shape so both feed the same
// shopping-route optimizer (internal/shoproute).
type ItemVendorOption struct {
	ItemID     int     `json:"item_id"`
	ItemName   string  `json:"item_name"`
	ZoneShort  string  `json:"zone_short"`
	ZoneName   string  `json:"zone_name"`
	VendorID   int     `json:"vendor_id"`
	VendorName string  `json:"vendor_name"`
	Price      int     `json:"price"` // base price in copper (approximate)
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
}

// NPCSpawnPoint represents a single spawn point for an NPC.
type NPCSpawnPoint struct {
	ID              int     `json:"id"`
	Zone            string  `json:"zone"`
	ZoneName        string  `json:"zone_name"`
	X               float64 `json:"x"`
	Y               float64 `json:"y"`
	Z               float64 `json:"z"`
	RespawnTime     int     `json:"respawn_time"`
	FastRespawnTime int     `json:"fast_respawn_time"`
}

// SpawnGroupMember is one NPC entry within a spawn group.
type SpawnGroupMember struct {
	NPCID  int    `json:"npc_id"`
	Name   string `json:"name"`
	Chance int    `json:"chance"`
}

// NPCSpawnGroup represents a spawn group and all of its NPC members.
type NPCSpawnGroup struct {
	ID              int                `json:"id"`
	Name            string             `json:"name"`
	RespawnTime     int                `json:"respawn_time"`
	FastRespawnTime int                `json:"fast_respawn_time"`
	Members         []SpawnGroupMember `json:"members"`
}

// NPCSpawns holds spawn point and spawn group data for an NPC.
type NPCSpawns struct {
	SpawnPoints []NPCSpawnPoint `json:"spawn_points"`
	SpawnGroups []NPCSpawnGroup `json:"spawn_groups"`
}

// RespawnInfo is one spawn2 row's respawn timing for an NPC name within a
// zone, in seconds. NPCID is the npc_types.id the row resolved to (the same
// name can map to multiple distinct NPC rows). Used by the death-timer
// (respawn) overlay engine. See GetRespawnTimesInZone.
type RespawnInfo struct {
	NPCID       int
	RespawnTime int // spawn2.respawntime, seconds
	Variance    int // spawn2.variance, seconds
	Level       int // npc_types.level, used by the fast-respawn reduction
	// RaidTarget is spawn2.raid_target_spawnpoint: the server never applies the
	// fast-respawn reduction to these in the open world.
	RaidTarget bool
	// SpawnID, X and Y are the spawn2 point (server coordinates, the same
	// convention as Zeal's GameX/GameY).
	SpawnID int
	X, Y    float64
}

// NPCSpellEntry is one castable spell on an NPC's spell list. Spells_new
// is joined so the frontend can show a name and link to the spell detail
// page without a follow-up request. Source identifies which npc_spells row
// the entry came from — for inherited entries (parent_list chain) this is
// the parent's name so the UI can label "(inherited from <X>)".
type NPCSpellEntry struct {
	SpellID     int    `json:"spell_id"`
	SpellName   string `json:"spell_name"`
	Type        int    `json:"type"` // AI category
	MinLevel    int    `json:"min_level"`
	MaxLevel    int    `json:"max_level"`
	ManaCost    int    `json:"mana_cost"`    // -1 = use spell default
	RecastDelay int    `json:"recast_delay"` // ms; -1 = use spell default
	Priority    int    `json:"priority"`
	SourceID    int    `json:"source_id"`
	SourceName  string `json:"source_name,omitempty"`
}

// NPCSpellProc names one of the three proc slots (attack/range/defensive).
// Resolved spell_name is included so the UI can render a link directly.
type NPCSpellProc struct {
	SpellID   int    `json:"spell_id"`
	SpellName string `json:"spell_name"`
	Chance    int    `json:"chance"`
}

// NPCSpells is the full /api/npcs/{id}/spells payload: the npc_spells row's
// procs + AI tuning metadata plus the resolved list of castable spells
// (own row + parent_list inheritance chain).
type NPCSpells struct {
	NPCSpellsID    int             `json:"npc_spells_id"`
	ListName       string          `json:"list_name"`
	AttackProc     *NPCSpellProc   `json:"attack_proc,omitempty"`
	RangeProc      *NPCSpellProc   `json:"range_proc,omitempty"`
	DefensiveProc  *NPCSpellProc   `json:"defensive_proc,omitempty"`
	Entries        []NPCSpellEntry `json:"entries"`
	FailRecast     int             `json:"fail_recast"`
	EngagedSelf    int             `json:"engaged_b_self_chance"`
	EngagedOther   int             `json:"engaged_b_other_chance"`
	EngagedDetri   int             `json:"engaged_d_chance"`
	PursueDetri    int             `json:"pursue_d_chance"`
	IdleBeneficial int             `json:"idle_b_chance"`
	// Summary is the distilled caster readout (highlights/procs/signature/class)
	// — the same data the NPC overlay shows. Populated by the API handler so the
	// database NPC page renders a consistent summary above the full spell list.
	Summary *NPCCasterSummary `json:"summary,omitempty"`
}

// ZoneConnection is a zone reachable via a zone line from a source zone.
type ZoneConnection struct {
	ZoneID    int    `json:"zone_id"`
	ShortName string `json:"short_name"`
	LongName  string `json:"long_name"`
	Expansion int    `json:"expansion"`
}

// ZoneGroundSpawn is an item that spawns on the ground in a zone.
type ZoneGroundSpawn struct {
	ID           int    `json:"id"`
	ItemID       int    `json:"item_id"`
	ItemName     string `json:"item_name"`
	Name         string `json:"name"`
	MaxAllowed   int    `json:"max_allowed"`
	RespawnTimer int    `json:"respawn_timer"`
}

// ZoneForageItem is an item obtainable via the Forage skill in a zone.
type ZoneForageItem struct {
	ID       int    `json:"id"`
	ItemID   int    `json:"item_id"`
	ItemName string `json:"item_name"`
	Chance   int    `json:"chance"`
	Level    int    `json:"level"`
}

// ZoneDropItem is an item that can drop from an NPC in a zone.
type ZoneDropItem struct {
	ItemID   int     `json:"item_id"`
	ItemName string  `json:"item_name"`
	NPCID    int     `json:"npc_id"`
	NPCName  string  `json:"npc_name"`
	Chance   float64 `json:"chance"`
}

// SearchResult wraps paginated query results.
type SearchResult[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total"`
}
