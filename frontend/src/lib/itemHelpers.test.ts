import { describe, expect, it } from 'vitest'
import { itemClassAllows, itemRaceAllows } from './itemHelpers'

describe('itemClassAllows', () => {
  it('checks the class bit, 0 meaning every class', () => {
    expect(itemClassAllows(1 << 13, 13)).toBe(true) // Enchanter
    expect(itemClassAllows(1 << 13, 0)).toBe(false) // Warrior
    expect(itemClassAllows(0, 5)).toBe(true)
    expect(itemClassAllows(32767, 14)).toBe(true)
  })
  it('is null when the class is unknown', () => {
    expect(itemClassAllows(1, null)).toBeNull()
    expect(itemClassAllows(1, -1)).toBeNull()
  })
})

describe('itemRaceAllows', () => {
  it('maps race ids onto the item race mask', () => {
    expect(itemRaceAllows(0x0001, 1)).toBe(true) // Human
    expect(itemRaceAllows(0x0800, 12)).toBe(true) // Gnome
    expect(itemRaceAllows(0x1000, 128)).toBe(true) // Iksar
    expect(itemRaceAllows(0x2000, 130)).toBe(true) // Vah Shir
    expect(itemRaceAllows(0x2000, 128)).toBe(false)
    expect(itemRaceAllows(65535, 9)).toBe(true)
  })
  it('is null when the race is unknown', () => {
    expect(itemRaceAllows(1, -1)).toBeNull()
    expect(itemRaceAllows(1, null)).toBeNull()
  })
})
