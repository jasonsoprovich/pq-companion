import { describe, expect, it } from 'vitest'
import type { ChatLine, ChatWindowDef } from '../types/chatWindow'
import { channelColor, displayText, lineColor, lineSegments, replyName, otherKindsOf, OTHER_KINDS, presetDef, trimBuckets } from './chatWindow'

function def(patch: Partial<ChatWindowDef['appearance']> = {}, sources: Partial<ChatWindowDef['sources']> = {}): ChatWindowDef {
  const d = presetDef('blank')
  return { ...d, sources: { ...d.sources, ...sources }, appearance: { ...d.appearance, ...patch } }
}

function line(channel: string, extra: Partial<ChatLine> = {}): ChatLine {
  return { seq: 0, ts: 0, channel, text: '', ...extra }
}

describe('category colors', () => {
  it('uses the category default', () => {
    expect(channelColor(def(), 'other:system')).toBe('#facc15')
    expect(channelColor(def(), 'other:combat')).toBe('#a1a1aa')
  })

  it('keeps a saved Other color for every kind', () => {
    const d = def({ channel_colors: { other: '#123456' } })
    expect(channelColor(d, 'other:system')).toBe('#123456')
    expect(lineColor(d, line('other', { kind: 'combat' }))).toBe('#123456')
  })

  it('lets a category color beat the Other color', () => {
    const d = def({ channel_colors: { other: '#123456', 'other:system': '#654321' } })
    expect(channelColor(d, 'other:system')).toBe('#654321')
    expect(channelColor(d, 'other:loot')).toBe('#123456')
  })

  it('never gives a category the named-channel color', () => {
    const d = def({ channel_colors: { named: '#00ffff' } })
    expect(channelColor(d, 'other:misc')).toBe('#a1a1aa')
    expect(channelColor(d, 'general')).toBe('#00ffff')
  })

  it('treats a line without a kind as misc, and a keep color still wins', () => {
    const d = def({ channel_colors: { 'other:misc': '#111111' } })
    expect(lineColor(d, line('other'))).toBe('#111111')
    expect(lineColor(d, line('other', { kind: 'system', color: '#ff0000' }))).toBe('#ff0000')
  })
})

describe('otherKindsOf', () => {
  it('is empty without other lines, every kind when unlimited', () => {
    expect(otherKindsOf(def())).toEqual([])
    expect(otherKindsOf(def({}, { other: true }))).toHaveLength(OTHER_KINDS.length)
    expect(otherKindsOf(def({}, { other: true, other_kinds: ['loot', 'system'] }))).toEqual(['system', 'loot'])
  })
})

describe('trimBuckets', () => {
  const mk = (spec: string): ChatLine[] =>
    [...spec].map((c, i) => line(c === 'o' ? 'other' : 'guild', { seq: i + 1 }))
  const seqs = (ls: ChatLine[]): string => ls.map((l) => l.seq).join('')

  it.each([
    ['cco', 2, '123'],
    ['ccco', 2, '234'],
    ['coooc', 2, '1345'],
    ['ooocccc', 3, '123567'],
    ['oooocccc', 3, '234678'],
  ])('%s max %i → %s', (spec, max, want) => {
    expect(seqs(trimBuckets(mk(spec), max))).toBe(want)
  })

  it('returns the same array when nothing goes', () => {
    const ls = mk('coc')
    expect(trimBuckets(ls, 5)).toBe(ls)
  })
})

describe('displayText', () => {
  const g = line('guild', { speaker: 'Xues', message: '53 cleric lfg', text: "Xues tells the guild, '53 cleric lfg'" })
  it('is the full text unless abbreviated', () => {
    expect(displayText(def(), g)).toBe(g.text)
  })
  it('abbreviates chat as Name: message', () => {
    const d = def({ abbreviated: true })
    expect(displayText(d, g)).toBe('Xues: 53 cleric lfg')
    const out = line('tell', { direction: 'out', speaker: 'Me', peer: 'Bob', message: 'hi', text: "You told Bob, 'hi'" })
    expect(displayText(d, out)).toBe('To Bob: hi')
    const other = line('other', { text: 'You have entered Qeynos.' })
    expect(displayText(d, other)).toBe(other.text)
  })
})

describe('replyName', () => {
  it('is the other player', () => {
    expect(replyName(line('guild', { speaker: 'Xues' }))).toBe('Xues')
    expect(replyName(line('tell', { direction: 'out', speaker: 'Me', peer: 'Bob' }))).toBe('Bob')
    expect(replyName(line('guild', { direction: 'out', speaker: 'Me' }))).toBeNull()
    expect(replyName(line('other', { text: 'x' }))).toBeNull()
  })
})

describe('lineSegments', () => {
  const guild = line('guild', {
    speaker: 'Bob', message: '😀 Peridot and Diamond',
    text: "Bob tells the guild, '😀 Peridot and Diamond'",
    links: [{ item_id: 2, name: 'Diamond', start: 15 }, { item_id: 1, name: 'Peridot', start: 3 }],
  })
  const segs = (d: ChatWindowDef, l: ChatLine) =>
    lineSegments(d, l).map((s) => (s.link ? `[${s.text}#${s.link.item_id}]` : s.text)).join('')

  it('places links in the full text', () => {
    expect(segs(def(), guild)).toBe("Bob tells the guild, '😀 [Peridot#1] and [Diamond#2]'")
  })
  it('places links in abbreviated text', () => {
    expect(segs(def({ abbreviated: true }), guild)).toBe('Bob: 😀 [Peridot#1] and [Diamond#2]')
  })
  it('places links in other lines', () => {
    const loot = line('other', {
      text: '--Bob has looted a Diamond.--', links: [{ item_id: 2, name: 'Diamond', start: 19 }],
    })
    expect(segs(def(), loot)).toBe('--Bob has looted a [Diamond#2].--')
  })
  it('leaves a link that misses its name as text', () => {
    const bad = { ...guild, links: [{ item_id: 9, name: 'Diamond', start: 40 }, { item_id: 1, name: 'Ruby', start: 3 }] }
    expect(segs(def(), bad)).toBe(guild.text)
  })
})

describe('item links off', () => {
  it('shows plain text', () => {
    const l = line('other', { text: 'a Diamond', links: [{ item_id: 1, name: 'Diamond', start: 2 }] })
    expect(lineSegments(def({ no_item_links: true }), l)).toEqual([{ text: 'a Diamond' }])
  })
})
