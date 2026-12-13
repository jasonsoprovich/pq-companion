// Bard instrument modifiers (items.bardtype / bardvalue). While the item is
// equipped, bard songs of the matching skill scale by bardvalue / 10, so 34
// is 3.4x, shown as +240% (the way most EQ item sites list it). "All
// Instruments" (the bard epic) applies to every song skill. EQMacEmu
// common/item_data.h; the backend math lives in db/instrument_mod.go.

export const INSTRUMENT_TYPES: { value: number; label: string }[] = [
  { value: 23, label: 'Wind' },
  { value: 24, label: 'Stringed' },
  { value: 25, label: 'Brass' },
  { value: 26, label: 'Percussion' },
  { value: 50, label: 'Singing' },
  { value: 51, label: 'All Instruments' },
]

// Item search filter value for "any instrument mod" (db.InstrumentFilterAny).
export const INSTRUMENT_FILTER_ANY = -1

export const INSTRUMENT_MOD_HINT =
  'Bard instrument modifier: songs of this skill are boosted by the percent ' +
  'while the item is equipped (only your best modifier counts).'

export interface InstrumentMod {
  skill: string
  // Raw bardvalue: 10 = 1.0x.
  value: number
}

// instrumentModOf returns the item's instrument mod, or null when it has
// none. Read defensively so an older backend without the fields yields null.
export function instrumentModOf(item: {
  bard_type?: number
  bard_value?: number
}): InstrumentMod | null {
  const value = item.bard_value ?? 0
  if (value <= 0) return null
  const type = item.bard_type ?? 0
  const label = INSTRUMENT_TYPES.find((t) => t.value === type)?.label
  return { skill: label ?? `Type ${type}`, value }
}

// instrumentModPct renders the bonus over base: 34 -> "+240%".
export function instrumentModPct(m: InstrumentMod): string {
  const pct = m.value * 10 - 100
  return `${pct >= 0 ? '+' : ''}${pct}%`
}

// instrumentModValue renders "+240% (3.4x)".
export function instrumentModValue(m: InstrumentMod): string {
  return `${instrumentModPct(m)} (${(m.value / 10).toFixed(1)}x)`
}

// instrumentModText renders "Stringed +240%".
export function instrumentModText(m: InstrumentMod): string {
  return `${m.skill} ${instrumentModPct(m)}`
}
