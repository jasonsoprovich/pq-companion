import type { MacroCommands, MacroCommandSlot } from '../types/zeal'

// Builds, reads back and checks the macro lines the command builder writes.
// The rules follow Zeal's handle_useitem / handle_swap (Zeal.cpp) and
// swap_inventory_slot_items_through_cursor (game_functions.cpp). Checks run
// against the last inventory export, so they only ever advise.

export interface SlotRef {
  bag: number
  slot: number
}

const AMMO = 20
const FIRST_GENERAL = 22
const LAST_GENERAL = 29
const BAG_COUNT = 8
const BAG_MAX_SLOTS = 10

const isWorn = (r: SlotRef): boolean => r.bag === 0 && r.slot <= AMMO

export const isEmpty = (s: MacroCommandSlot): boolean => s.item_id === 0

const sameSlot = (a: SlotRef, b: SlotRef): boolean => a.bag === b.bag && a.slot === b.slot

// ── Building ─────────────────────────────────────────────────────────────────

export function itemCommand(r: SlotRef): string {
  return r.bag > 0 ? `/useitem ${r.bag} ${r.slot}` : `/useitem ${r.slot}`
}

export const itemByNameCommand = (name: string): string => `/useitem ${name}`

export const swapCommand = (a: SlotRef, b: SlotRef): string =>
  `/swap ${a.bag} ${a.slot} ${b.bag} ${b.slot}`

export const swapByNameCommand = (a: SlotRef, name: string): string =>
  `/swap ${a.bag} ${a.slot} ${name}`

export const aaCommand = (id: number): string => `/alt activate ${id}`

export const disciplineCommand = (keyword: string): string => `/discipline ${keyword}`

// withPause adds the client's native delay prefix, in tenths of a second.
export function withPause(command: string, tenths: number): string {
  return command && tenths > 0 ? `/pause ${tenths}, ${command}` : command
}

// ── Reading a line back ──────────────────────────────────────────────────────

export type ParsedLine =
  | { kind: 'useitem'; ref: SlotRef }
  | { kind: 'useitem'; name: string }
  | { kind: 'swap'; a: SlotRef; b: SlotRef }
  | { kind: 'swap'; a: SlotRef; name: string }
  | { kind: 'invalid'; reason: string }

const isInt = (s: string | undefined): s is string => s !== undefined && /^-?\d+$/.test(s)

const SWAP_USAGE = 'Needs two slots, or a slot and an item name'

function bagRangeError(r: SlotRef): string | null {
  if (r.bag < 0 || r.bag > BAG_COUNT) return `There is no bag ${r.bag}; bags are 1 to ${BAG_COUNT}`
  if (r.bag > 0 && (r.slot < 1 || r.slot > BAG_MAX_SLOTS)) {
    return `Bag slots are 1 to ${BAG_MAX_SLOTS}, not ${r.slot}`
  }
  if (r.bag === 0 && (r.slot < 0 || r.slot > LAST_GENERAL)) {
    return `Inventory slots are 0 to ${LAST_GENERAL}, not ${r.slot}`
  }
  return null
}

// parseLine reads a /useitem or /swap line, with or without a /pause in
// front. Returns null for anything else, and for a command still being typed.
export function parseLine(line: string): ParsedLine | null {
  const command = line.replace(/^\s*\/pause\b[^,]*,/i, '')
  const args = command.trim().split(/\s+/)
  const verb = args.shift()?.toLowerCase()
  if (args.length === 0 || args[0] === '') return null

  if (verb === '/useitem') {
    if (args[args.length - 1] === 'quiet') args.pop()
    if (args.length === 0) return null
    if (args.length === 1 && isInt(args[0])) {
      const ref = { bag: 0, slot: Number(args[0]) }
      if (ref.slot === AMMO + 1) return { kind: 'invalid', reason: 'Slot 21 is not used; ammo is 20' }
      const reason = bagRangeError(ref)
      return reason ? { kind: 'invalid', reason } : { kind: 'useitem', ref }
    }
    if (args.length === 2 && isInt(args[0]) && isInt(args[1])) {
      const ref = { bag: Number(args[0]), slot: Number(args[1]) }
      if (ref.bag === 0) return { kind: 'invalid', reason: 'For a worn or general slot, use just the slot number' }
      const reason = bagRangeError(ref)
      return reason ? { kind: 'invalid', reason } : { kind: 'useitem', ref }
    }
    return { kind: 'useitem', name: args.join(' ') }
  }

  if (verb === '/swap') {
    if (args.length < 3 || !isInt(args[0]) || !isInt(args[1])) {
      return { kind: 'invalid', reason: SWAP_USAGE }
    }
    // Unlike /useitem, /swap also reads slot 21 as ammo.
    const ref = (bag: string, slot: string): SlotRef => {
      const r = { bag: Number(bag), slot: Number(slot) }
      return r.bag === 0 && r.slot === AMMO + 1 ? { bag: 0, slot: AMMO } : r
    }
    const a = ref(args[0], args[1])
    const aError = bagRangeError(a)
    if (aError) return { kind: 'invalid', reason: aError }
    if (args.length === 4 && isInt(args[2]) && isInt(args[3])) {
      const b = ref(args[2], args[3])
      const bError = bagRangeError(b)
      return bError ? { kind: 'invalid', reason: bError } : { kind: 'swap', a, b }
    }
    return { kind: 'swap', a, name: args.slice(2).join(' ') }
  }
  return null
}

// ── Name lookup ──────────────────────────────────────────────────────────────

const startsWith = (s: MacroCommandSlot, name: string): boolean =>
  !isEmpty(s) && s.name.startsWith(name)

// /swap searches bag by bag (General 1, its contents, General 2, …), which is
// the order the export lists them in. Worn slots are never searched.
export function findForSwap(slots: MacroCommandSlot[], name: string): MacroCommandSlot | null {
  return slots.find((s) => !isWorn(s) && startsWith(s, name)) ?? null
}

// /useitem searches worn slots, then general slots, then bag contents, and
// passes over anything it can't click.
export function findForUse(slots: MacroCommandSlot[], name: string): MacroCommandSlot | null {
  const ready = slots.filter((s) => s.click !== '' && s.click_blocked === '' && startsWith(s, name))
  return ready.find(isWorn) ?? ready.find((s) => s.bag === 0) ?? ready[0] ?? null
}

// ── Checking against the last export ─────────────────────────────────────────

type Lookup =
  | { slot: MacroCommandSlot }
  | { problem: string }
  | { unknown: true } // the export can't tell us

function lookup(data: MacroCommands, r: SlotRef): Lookup {
  if (!data.inventory_at || (isWorn(r) && !data.worn_known)) return { unknown: true }
  const slot = data.slots.find((s) => sameSlot(s, r))
  if (slot) return { slot }
  const bag = data.slots.find((s) => s.bag === 0 && s.slot === FIRST_GENERAL - 1 + r.bag)
  if (r.bag === 0 || !bag) return { unknown: true }
  if (bag.capacity === 0) return { problem: `There is no bag in general slot ${r.bag}` }
  return { problem: `Bag ${r.bag} only has ${bag.capacity} slots` }
}

// moveProblem says why item can't go into dest, or null when it looks fine.
// Lore, level and two-handed rules aren't checked.
function moveProblem(
  data: MacroCommands,
  item: MacroCommandSlot,
  dest: MacroCommandSlot,
): string | null {
  if (isEmpty(item)) return null
  if (!item.swappable) return `${item.name} can’t be swapped (bags and books can’t)`
  if (isWorn(dest)) {
    if ((item.worn_mask & (1 << (dest.slot + 1))) === 0) return `${item.name} can’t be worn in ${dest.label}`
    if (!item.wearable) return `This character can’t wear ${item.name}`
  }
  if (dest.bag > 0) {
    const bag = data.slots.find((s) => s.bag === 0 && s.slot === FIRST_GENERAL - 1 + dest.bag)
    if (bag && item.size > bag.bag_size) return `${item.name} is too big for bag ${dest.bag}`
  }
  return null
}

// swapProblem says why two slots can't be swapped, or null when it looks fine.
export function swapProblem(
  data: MacroCommands,
  a: MacroCommandSlot,
  b: MacroCommandSlot,
): string | null {
  if (sameSlot(a, b)) return 'Both sides are the same slot'
  if (isEmpty(a) && isEmpty(b)) return 'Both slots are empty'
  return moveProblem(data, a, b) ?? moveProblem(data, b, a)
}

// canSwapByName: the name form finds b's item, and not a different one that
// comes earlier and starts with the same name.
export function canSwapByName(data: MacroCommands, b: MacroCommandSlot): boolean {
  return !isWorn(b) && !isEmpty(b) && findForSwap(data.slots, b.name)?.item_id === b.item_id
}

export function canUseByName(data: MacroCommands, s: MacroCommandSlot): boolean {
  return findForUse(data.slots, s.name)?.item_id === s.item_id
}

export const describeSlot = (s: MacroCommandSlot): string =>
  `${s.label}: ${isEmpty(s) ? 'empty' : s.name}`

export interface LineCheck {
  summary: string // what the line refers to, '' when unknown
  warning: string | null
}

const NOTHING: LineCheck = { summary: '', warning: null }

function wrongMatch(
  slots: MacroCommandSlot[],
  match: MacroCommandSlot,
  name: string,
): string | null {
  if (match.name === name || !slots.some((s) => s.name === name)) return null
  return `This finds ${match.name} before ${name}`
}

// checkLine explains a /useitem or /swap line using the last export. Returns
// null for any other line. With no usable export only the syntax is checked.
export function checkLine(line: string, data: MacroCommands | null): LineCheck | null {
  const p = parseLine(line)
  if (!p) return null
  if (p.kind === 'invalid') return { summary: '', warning: p.reason }
  // This one needs no inventory to spot.
  if (p.kind === 'swap' && 'b' in p && sameSlot(p.a, p.b)) {
    return { summary: '', warning: 'Both sides are the same slot' }
  }
  if (!data?.inventory_at) return NOTHING

  if (p.kind === 'useitem') {
    if ('name' in p) {
      const match = findForUse(data.slots, p.name)
      if (!match) {
        // A worn item would be missing from the list, not from the character.
        return data.worn_known
          ? { summary: '', warning: `Nothing clickable starts with “${p.name}”` }
          : NOTHING
      }
      return { summary: describeSlot(match), warning: wrongMatch(data.slots, match, p.name) }
    }
    const found = lookup(data, p.ref)
    if ('unknown' in found) return NOTHING
    if ('problem' in found) return { summary: '', warning: found.problem }
    const s = found.slot
    let warning: string | null = null
    if (isEmpty(s)) warning = 'That slot is empty'
    else if (!s.click) warning = `${s.name} has no click effect`
    else if (s.click_blocked) warning = `${s.name} ${s.click_blocked}`
    return { summary: describeSlot(s), warning }
  }

  const a = lookup(data, p.a)
  if ('problem' in a) return { summary: '', warning: a.problem }
  let b: Lookup
  let nameWarning: string | null = null
  if ('name' in p) {
    const match = findForSwap(data.slots, p.name)
    if (!match) return { summary: '', warning: `Nothing in your bags starts with “${p.name}”` }
    nameWarning = wrongMatch(data.slots.filter((s) => !isWorn(s)), match, p.name)
    b = { slot: match }
  } else {
    b = lookup(data, p.b)
    if ('problem' in b) return { summary: '', warning: b.problem }
  }
  if ('unknown' in a || 'unknown' in b) return { summary: '', warning: nameWarning }
  return {
    summary: `${describeSlot(a.slot)} ↔ ${describeSlot(b.slot)}`,
    warning: nameWarning ?? swapProblem(data, a.slot, b.slot),
  }
}
