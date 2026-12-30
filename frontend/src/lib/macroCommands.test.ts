import { describe, expect, it } from 'vitest'
import type { MacroCommands, MacroCommandSlot } from '../types/zeal'
import {
  canSwapByName,
  canUseByName,
  checkLine,
  findForSwap,
  findForUse,
  parseLine,
  swapByNameCommand,
  swapCommand,
  itemByNameCommand,
  itemCommand,
  withPause,
} from './macroCommands'

let nextId = 1
function slot(label: string, bag: number, n: number, item: Partial<MacroCommandSlot> = {}): MacroCommandSlot {
  return {
    label, bag, slot: n, item_id: item.name ? nextId++ : 0, name: '', icon: 0, count: 1,
    click: '', click_blocked: '', capacity: 0, bag_size: 0,
    swappable: true, wearable: true, worn_mask: 0, size: 1, ...item,
  }
}
const PRIMARY = 1 << 13
const HEAD = 1 << 2

const data: MacroCommands = {
  inventory_at: '2026-12-29T00:00:00Z',
  worn_known: true,
  class_known: true,
  aas: [],
  disciplines: [],
  slots: [
    slot('Left Ear', 0, 0),
    slot('Head', 0, 1, { name: 'Prelate Helm', worn_mask: HEAD, click: 'Heal' }),
    slot('Primary', 0, 12, { name: 'Sprinkler', worn_mask: PRIMARY, size: 3 }),
    slot('Ammo', 0, 20),
    slot('General 1', 0, 22, { name: 'Tiny Pouch', capacity: 4, bag_size: 1, swappable: false }),
    slot('Bag 1 slot 1', 1, 1, { name: 'Wand of Ice', worn_mask: PRIMARY, click: 'Frost' }),
    slot('Bag 1 slot 2', 1, 2, { name: 'Boots', click: 'Run', click_blocked: 'only works while worn' }),
    slot('Bag 1 slot 3', 1, 3),
    slot('General 2', 0, 23, { name: 'Wand of Ice Storms', worn_mask: PRIMARY, click: 'Storm' }),
    slot('General 3', 0, 24, { name: 'Stein', worn_mask: PRIMARY, wearable: false }),
  ],
}
const warn = (line: string, d: MacroCommands | null = data) => checkLine(line, d)?.warning ?? null

describe('building and parsing', () => {
  it('round-trips every form, behind a pause too', () => {
    const bag = { bag: 5, slot: 3 }
    const worn = { bag: 0, slot: 12 }
    for (const [line, want] of [
      [itemCommand(worn), { kind: 'useitem', ref: worn }],
      [itemCommand(bag), { kind: 'useitem', ref: bag }],
      [itemByNameCommand("Journeyman's Boots"), { kind: 'useitem', name: "Journeyman's Boots" }],
      [swapCommand(worn, bag), { kind: 'swap', a: worn, b: bag }],
      [swapByNameCommand(worn, 'Cloak of Flames'), { kind: 'swap', a: worn, name: 'Cloak of Flames' }],
    ] as const) {
      expect(parseLine(line)).toEqual(want)
      expect(parseLine(withPause(line, 5))).toEqual(want)
    }
    expect(withPause('/swap 0 12 8 6', 5)).toBe('/pause 5, /swap 0 12 8 6')
    expect(withPause('/sit', 0)).toBe('/sit')
  })

  it('accepts a trailing quiet', () => {
    expect(parseLine('/useitem 16 quiet')).toEqual({ kind: 'useitem', ref: { bag: 0, slot: 16 } })
    expect(parseLine('/useitem 8 3 quiet')).toEqual({ kind: 'useitem', ref: { bag: 8, slot: 3 } })
    expect(parseLine('/useitem Boots quiet')).toEqual({ kind: 'useitem', name: 'Boots' })
  })

  it('treats slot 21 as ammo for /swap only', () => {
    expect(parseLine('/useitem 21')?.kind).toBe('invalid')
    expect(parseLine('/swap 0 21 1 1')).toEqual({
      kind: 'swap', a: { bag: 0, slot: 20 }, b: { bag: 1, slot: 1 },
    })
  })

  it('rejects numbers Zeal would, and ignores other lines', () => {
    for (const bad of ['/useitem 30', '/useitem 9 1', '/useitem 1 11', '/useitem 0 5', '/swap 0 12', '/swap 0 30 1 1', '/swap 0 1 9 1']) {
      expect(parseLine(bad)?.kind, bad).toBe('invalid')
    }
    for (const other of ['', '/useitem', '/swap ', '/useexact Boots', '/pause 5', '/say /swap 1']) {
      expect(parseLine(other), other).toBeNull()
    }
  })
})

describe('name lookup', () => {
  it('searches in a different order for each command', () => {
    // Bag 1's contents come before General 2 for /swap, after it for /useitem.
    expect(findForSwap(data.slots, 'Wand')?.name).toBe('Wand of Ice')
    expect(findForUse(data.slots, 'Wand')?.name).toBe('Wand of Ice Storms')
    expect(findForSwap(data.slots, 'Prelate')).toBeNull()
    expect(findForUse(data.slots, 'Boots')).toBeNull()
  })

  it('only offers a name that finds the right item', () => {
    const [ice, storms] = [data.slots[5], data.slots[8]]
    expect(canSwapByName(data, ice)).toBe(true)
    expect(canSwapByName(data, storms)).toBe(true)
    expect(canUseByName(data, ice)).toBe(false)
    expect(canSwapByName(data, data.slots[2])).toBe(false) // worn
    expect(warn('/useitem Wand of Ice')).toContain('Wand of Ice Storms')
    expect(warn('/swap 0 12 wand of ice')).toContain('Nothing in your bags')
  })
})

describe('checkLine', () => {
  it('describes a good line without a warning', () => {
    expect(checkLine('/pause 5, /swap 0 12 1 3', data)?.warning).toContain('too big for bag 1')
    expect(checkLine('/swap 0 12 0 23', data)).toEqual({
      summary: 'Primary: Sprinkler ↔ General 2: Wand of Ice Storms', warning: null,
    })
    expect(checkLine('/useitem 1', data)).toEqual({ summary: 'Head: Prelate Helm', warning: null })
    expect(checkLine('/swap 0 1 1 3', data)?.warning).toBeNull() // one side empty
    expect(checkLine('/say hi', data)).toBeNull()
  })

  it('warns about slots', () => {
    expect(warn('/useitem 0')).toContain('empty')
    expect(warn('/useitem 12')).toContain('no click effect')
    expect(warn('/useitem 1 2')).toContain('only works while worn')
    expect(warn('/useitem 1 5')).toContain('only has 4 slots')
    expect(warn('/useitem 2 1')).toContain('no bag')
    expect(warn('/swap 0 12 0 12')).toContain('same slot')
    expect(warn('/swap 0 0 1 3')).toContain('Both slots are empty')
  })

  it('checks the fit both ways', () => {
    expect(warn('/swap 0 1 0 23')).toContain('can’t be worn in Head')
    expect(warn('/swap 0 23 0 1')).toContain('can’t be worn in Head')
    expect(warn('/swap 0 12 0 24')).toContain('can’t wear Stein')
    expect(warn('/swap 0 22 1 3')).toContain('can’t be swapped')
  })

  it('never reports unknown as empty', () => {
    const none = { ...data, inventory_at: null, slots: [] }
    for (const line of ['/useitem 0', '/useitem 1 5', '/useitem Boots', '/swap 0 0 1 3', '/swap 0 1 Boots']) {
      expect(warn(line, none), line).toBeNull()
      expect(warn(line, null), line).toBeNull()
    }
    expect(warn('/useitem 30', none)).not.toBeNull()
    expect(warn('/swap 1 1 1 1', none)).toContain('same slot')
    const noWorn = { ...data, worn_known: false, slots: data.slots.filter((s) => s.bag > 0 || s.slot > 20) }
    expect(warn('/useitem 0', noWorn)).toBeNull()
    expect(warn('/useitem Prelate', noWorn)).toBeNull()
    expect(warn('/swap 0 12 1 1', noWorn)).toBeNull()
  })
})
