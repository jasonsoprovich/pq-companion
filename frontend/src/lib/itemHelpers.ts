import {
  baneBodyLabel as enumBaneBodyLabel,
  baneRaceLabel as enumBaneRaceLabel,
  decodeItemClasses,
  decodeItemRaces,
  decodeItemSlots,
  itemTypeLabel as enumItemTypeLabel,
} from './enumsCache'

// ── In-game item link ─────────────────────────────────────────────────────────

// Project Quarm runs on EQMacEmu, which uses the classic Mac-era link format
// rather than the modern live-EQ `\aITEM 0 0 0…:Name\a/` form. The link is
// wrapped in DC2 (CTRL-R, 0x12) control characters with the item ID padded to
// 6 decimal digits ahead of the name, e.g. PQDI produces:
//   \x12025208 War Bow of Rallos Zek\x12
// EQ strips the DC2 chars and renders the name as a clickable link in chat.
const DC2 = '\x12'

export function inGameItemLink(itemId: number, itemName: string): string {
  const paddedId = String(itemId).padStart(6, '0')
  return `${DC2}${paddedId} ${itemName}${DC2}`
}

// ── Slot / Class / Race bitmasks ───────────────────────────────────────────────
//
// Bit → label maps live in the canonical Go catalog
// (backend/internal/db/enums/item_bitmasks.go). Decomposition lives on
// the client via the cache helpers so the API stays a thin static
// payload.

export function decodeSlots(mask: number): string[] {
  return decodeItemSlots(mask)
}

export function slotsLabel(mask: number): string {
  if (mask === 0) return 'None'
  return decodeSlots(mask).join(', ')
}

export function decodeClasses(mask: number): string[] {
  return decodeItemClasses(mask)
}

export function classesLabel(mask: number): string {
  return decodeClasses(mask).join(', ')
}

export function decodeRaces(mask: number): string[] {
  return decodeItemRaces(mask)
}

// Item race-mask bit for each playable race id (the mask skips the gap
// between Gnome and Iksar).
const RACE_BIT: Record<number, number> = {
  1: 1 << 0, 2: 1 << 1, 3: 1 << 2, 4: 1 << 3, 5: 1 << 4, 6: 1 << 5, 7: 1 << 6,
  8: 1 << 7, 9: 1 << 8, 10: 1 << 9, 11: 1 << 10, 12: 1 << 11, 128: 1 << 12,
  130: 1 << 13, 330: 1 << 14,
}

/** Whether a class (0-14 EQ class index) can use an item's class mask; null
 *  when the class is unknown. A 0 mask means every class. */
export function itemClassAllows(mask: number, classIndex: number | null): boolean | null {
  if (classIndex == null || classIndex < 0 || classIndex > 14) return null
  return mask === 0 || (mask & (1 << classIndex)) !== 0
}

/** Whether a race (EQ race id) can use an item's race mask; null when the
 *  race is unknown. A 0 mask means every race. */
export function itemRaceAllows(mask: number, raceId: number | null): boolean | null {
  const bit = raceId == null ? undefined : RACE_BIT[raceId]
  if (bit === undefined) return null
  return mask === 0 || (mask & bit) !== 0
}

export function racesLabel(mask: number): string {
  return decodeRaces(mask).join(', ')
}

// ── Item type ──────────────────────────────────────────────────────────────────

// Item type labels live in the canonical Go catalog
// (backend/internal/db/enums/item_type.go). itemTypeLabel re-exports the
// cache-backed helper so existing call sites still import from this
// module.

export function itemTypeLabel(itemType: number): string {
  return enumItemTypeLabel(itemType)
}

/** Returns the display label accounting for item_class (container/book) overrides. */
export function effectiveItemTypeLabel(itemClass: number, itemType: number): string {
  if (itemClass === 1) return 'Container'
  if (itemClass === 2) return 'Book'
  return itemTypeLabel(itemType)
}

/** Returns true if the item is a lore (unique) item — EQ stores this as lore string starting with '*'. */
export function isLoreItem(lore: string): boolean {
  return lore.startsWith('*')
}

// itemtype 21 = Potion, EQ's single-use consumable category — it poofs at 0
// charges and is never recharge-able at an NPC, unlike other charged clickies
// (armor/misc/instrument types). No explicit "rechargeable" flag exists in
// Quarm's data, so this is a heuristic, not a certainty — see
// docs/item-recharge-feasibility.md for the research behind it.
const ITEM_TYPE_POTION = 21

/** Returns true if a charged clicky item is likely recharge-able at an NPC (heuristic — see comment above). */
export function isLikelyRechargeable(maxCharges: number, clickEffect: number, itemType: number): boolean {
  return maxCharges > 1 && clickEffect > 0 && itemType !== ITEM_TYPE_POTION
}

// ── Size ───────────────────────────────────────────────────────────────────────

const SIZE_NAMES = ['Tiny', 'Small', 'Medium', 'Large', 'Giant', 'Gigantic']

export function sizeLabel(size: number): string {
  return SIZE_NAMES[size] ?? `Size ${size}`
}

// ── Price (copper → pp/gp/sp/cp) ──────────────────────────────────────────────

export function priceLabel(copper: number): string {
  if (copper === 0) return '0 cp'
  const pp = Math.floor(copper / 1000)
  const gp = Math.floor((copper % 1000) / 100)
  const sp = Math.floor((copper % 100) / 10)
  const cp = copper % 10
  const parts: string[] = []
  if (pp) parts.push(`${pp}pp`)
  if (gp) parts.push(`${gp}gp`)
  if (sp) parts.push(`${sp}sp`)
  if (cp) parts.push(`${cp}cp`)
  return parts.join(' ')
}

// ── Bane damage body type ──────────────────────────────────────────────────────
//
// Bane body labels live in the canonical Go catalog
// (backend/internal/db/enums/bane_body.go).

export function baneBodyLabel(bodyType: number): string {
  return enumBaneBodyLabel(bodyType)
}

// ── Bane damage race ──────────────────────────────────────────────────────────

// Bane race labels live in the canonical Go catalog
// (backend/internal/db/enums/bane_race.go).
export function baneRaceLabel(raceId: number): string {
  return enumBaneRaceLabel(raceId)
}

// ── Weight (tenths of a pound) ─────────────────────────────────────────────────

export function weightLabel(w: number): string {
  return `${(w / 10).toFixed(1)}`
}

// ── Weapon damage ratio ────────────────────────────────────────────────────────
//
// pqdi.cc and the in-game tooltips show the damage-to-delay ratio for weapons.
// The base ratio is damage/delay; the bane ratio is the effective ratio against
// the bane target, i.e. (damage + bane) / delay. Both are shown to four decimal
// places in front of the raw values, e.g. "(Ratio: 0.3500) | 7 / 20".

export function weaponRatioLabel(damage: number, delay: number): string {
  const dmgDelay = `${damage} / ${delay}`
  if (delay <= 0) return dmgDelay
  return `(Ratio: ${(damage / delay).toFixed(4)}) | ${dmgDelay}`
}

export function baneRatioLabel(damage: number, delay: number, bane: number): string {
  const baneAmt = `+${bane}`
  if (delay <= 0) return baneAmt
  return `(Ratio: ${((damage + bane) / delay).toFixed(4)}) | ${baneAmt}`
}
