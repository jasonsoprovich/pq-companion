import type { NPCZone } from './npc'

// Mod2Stats are the PoP-style "mod2" item stats (backend db.Mod2Stats). Item
// carries them as optional flattened fields; character gear totals carry a
// full set.
export interface Mod2Stats {
  accuracy: number
  avoidance: number
  strikethrough: number
  stun_resist: number
  combat_effects: number
  spell_shield: number
  shielding: number
  damage_shield: number
}

export interface Item {
  id: number
  name: string
  lore: string
  id_file: string
  item_class: number // 0=common, 1=container, 2=book
  item_type: number

  // Combat
  damage: number
  delay: number
  range: number
  ac: number
  bane_amt: number
  bane_body: number
  bane_race: number

  // Stats
  hp: number
  mana: number
  str: number
  sta: number
  agi: number
  dex: number
  wis: number
  int: number
  cha: number

  // Resists
  mr: number
  cr: number
  dr: number
  fr: number
  pr: number

  // PoP item stats (Accuracy, Strikethrough, ...). Optional so data from an
  // older backend still type-checks; see lib/itemMod2.ts.
  accuracy?: number
  avoidance?: number
  strikethrough?: number
  stun_resist?: number
  combat_effects?: number
  spell_shield?: number
  shielding?: number
  damage_shield?: number

  // Flags
  magic: number
  nodrop: number
  norent: number
  lore_flag: number

  // Equipment
  slots: number
  classes: number
  races: number
  weight: number
  size: number

  // Levels
  rec_level: number
  // Item skill modifier: +skill_mod_value% to skill skill_mod_type (see
  // lib/itemSkillMod.ts). Optional for older backends.
  skill_mod_type?: number
  skill_mod_value?: number
  // Bard instrument modifier (see lib/itemInstrumentMod.ts). Optional for
  // older backends.
  bard_type?: number
  bard_value?: number
  req_level: number

  // Effects
  click_effect: number
  click_name: string
  proc_effect: number
  proc_name: string
  worn_effect: number
  worn_name: string
  worn_level: number
  // Derived: effective worn haste % for SPA 11/119 worn effects (e.g. spell
  // 998 "Haste"). 0 / undefined when the worn effect is not a haste spell.
  worn_haste_pct?: number
  focus_effect: number
  focus_name: string
  /** Spell a scroll/tome teaches; 0 for non-scrolls. */
  scroll_effect: number
  scroll_name: string
  // Limited-use charge count for click items. -1 (and occasionally 0) is the
  // sentinel for unlimited/permanent clickies; a positive value is a real cap.
  max_charges: number

  // Container
  bag_size: number
  bag_slots: number
  bag_type: number

  // Stack
  stackable: number
  stack_size: number

  price: number
  icon: number
  min_status: number

  // Duplicate-name collapse (set by GET /items/:id; absent in list views).
  // The dump ships several rows per item name; lists show only the canonical
  // one. variant_ids are the other rows sharing this name (hidden from lists,
  // fetchable by id). canonical_id points back to the main row when this item
  // is itself a variant.
  variant_ids?: number[]
  canonical_id?: number
}

export interface ItemSourceNPC {
  id: number
  name: string
  zone_name: string
  zone_short_name: string
  drop_rate?: number
  min_looter_level?: number
  // scripted is true when the source comes from scriptedLootByNPC (Go) — a
  // quest Lua script grants the item directly, with no lootdrop DB row at
  // all, so drop_rate here is the script's own chance rather than a
  // DB-derived rate.
  scripted?: boolean
  // Every zone the NPC appears in; zone_name/zone_short_name are the first.
  zones?: NPCZone[]
}

export interface ItemForageZone {
  zone_short_name: string
  zone_name: string
  chance: number
}

export interface ItemGroundSpawnZone {
  zone_short_name: string
  zone_name: string
  name: string
  max_allowed: number
  respawn_timer: number
}

export interface ItemTradeskillEntry {
  recipe_id: number
  recipe_name: string
  tradeskill: number
  trivial: number
  role: 'product' | 'ingredient'
  count: number
}

export interface ItemSources {
  drops: ItemSourceNPC[]
  merchants: ItemSourceNPC[]
  forage_zones: ItemForageZone[]
  ground_spawns: ItemGroundSpawnZone[]
  tradeskills: ItemTradeskillEntry[]
  // PoP armor molds: the class items this mold combines into, or — for one
  // of those class items — the mold it is made from.
  mold_products?: MoldProduct[]
  made_from_mold?: MoldRef
}

// MoldItemRef is a named item in a mold recipe (count set for inputs).
export interface MoldItemRef {
  item_id: number
  name: string
  icon: number
  count?: number
}

// MoldProduct is one class item a PoP armor mold/pattern can become.
export interface MoldProduct {
  item_id: number
  name: string
  icon: number
  classes: number
  class_label: string
  recipe_id: number
  container: MoldItemRef
  inputs: MoldItemRef[]
  tools: MoldItemRef[]
}

// MoldRef is the mold a class item is combined from (nodrop 0 = NO DROP).
export interface MoldRef {
  id: number
  name: string
  icon: number
  nodrop: number
}

// ItemRef is a lightweight item link (id + name) used in quest entries.
export interface ItemRef {
  id: number
  name: string
}

// ItemQuestRef is one quest's involvement with an item: the NPC and zone, plus
// the related items (rewards granted in exchange for this item as a turn-in).
// Derived from the Quarm quest scripts, not the item DB tables.
export interface ItemQuestRef {
  npc: string
  zone_short_name: string
  zone_name: string
  related_items?: ItemRef[]
}

// FactionDeltaRef is one resolved faction adjustment a dialogue branch
// applies, pulled from the quest script's own Faction() call — the one place
// a numeric faction amount exists at all (the in-game log only ever prints
// direction, never a number).
export interface FactionDeltaRef {
  faction_id: number
  faction_name: string
  delta: number
}

// QuestDialogueLine is one branch of a quest walkthrough: the player action
// that triggers it (say `triggers` keywords, or turn in `turnin` items; both
// empty = hail/unconditional), the NPC's `text`, any items it `grants`, and
// any faction standing it adjusts.
export interface QuestDialogueLine {
  triggers?: string[]
  turnin?: ItemRef[]
  text?: string
  grants?: ItemRef[]
  factions?: FactionDeltaRef[]
}

// WalkthroughQuest is one NPC's full quest walkthrough.
export interface WalkthroughQuest {
  npc: string
  zone_short_name: string
  zone_name: string
  dialogue: QuestDialogueLine[]
}

export interface ItemQuests {
  walkthrough: WalkthroughQuest[]
  used_in: ItemQuestRef[]
}

// QuestSummary is one browsable quest (by giver NPC + zone) for the database
// explorer's Quests section. Dialogue is the full walkthrough for the expanded
// card view.
export interface QuestSummary {
  npc: string
  zone_short_name: string
  zone_name: string
  rewards: ItemRef[]
  turnins: ItemRef[]
  dialogue?: QuestDialogueLine[]
}

export interface SearchResult<T> {
  items: T[]
  total: number
}

// ── Item shopping route ──────────────────────────────────────────────────────
// Mirrors the spell shopping-route shapes in types/spell.ts (same solver,
// same response shape) but for items bought directly rather than via a
// spell's teaching scroll. Used by the recipe view's "find vendors for these
// components" action.

export type ZoneAlignment = 'good' | 'neutral' | 'evil'

export interface ShoppingListItem {
  id: number
  name: string
}

export interface ItemShoppingVendor {
  id: number
  name: string
  x: number
  y: number
  item_ids: number[]
}

export interface ItemShoppingStop {
  zone_short: string
  zone_name: string
  reason: 'anchor' | 'greedy'
  alignment: ZoneAlignment
  items: ShoppingListItem[]
  vendors: ItemShoppingVendor[]
}

export interface ItemShoppingCandidateZone {
  zone_short: string
  zone_name: string
  alignment: ZoneAlignment
  item_count: number
}

export interface ItemShoppingRoute {
  stops: ItemShoppingStop[]
  unavailable: ShoppingListItem[]
  excluded_by_alignment: ShoppingListItem[]
  excluded_by_expansion: ShoppingListItem[]
  excluded_by_zone: ShoppingListItem[]
  candidate_zones: ItemShoppingCandidateZone[]
  total_zones: number
  total_items: number
}

export interface ItemShoppingRouteOptions {
  excludeAlignments?: ZoneAlignment[]
  startZone?: string
  excludeZones?: string[]
}

// One in-game item window opened, from the Zeal item pipe message — mirrors
// Go itemdisplay.Shown. simulated marks the developer simulate endpoint.
export interface ItemDisplayShown {
  item_id: number
  name: string
  character?: string
  at: string
  simulated?: boolean
}
