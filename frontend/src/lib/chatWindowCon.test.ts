import { describe, expect, it } from 'vitest'
import type { ChatLine, ChatWindowDef } from '../types/chatWindow'
import { conSegments, lineColor } from './chatWindow'
import { CON_HEX } from './conColor'
import { BUCKET_COLOR } from './factionBuckets'

const def = (con_style?: ChatWindowDef['appearance']['con_style']): ChatWindowDef => ({
  name: 'w',
  enabled: true,
  sources: { channels: [], other: true },
  keep: [],
  hide: [],
  appearance: { font_scale: 1, opacity: 1, show_timestamps: false, show_channel: false, con_style },
  max_lines: 0,
})

const line: ChatLine = {
  seq: 1,
  ts: 0,
  channel: 'other',
  kind: 'misc',
  con: 'green',
  text: 'a gnoll scowls at you, ready to attack -- You could probably win this fight.',
}

describe('con coloring', () => {
  it('colors the whole line by level by default', () => {
    expect(lineColor(def(), line)).toBe(CON_HEX.green)
    expect(conSegments(def(), line)).toBeNull()
  })

  it('leaves the line alone when off', () => {
    expect(lineColor(def('off'), line)).not.toBe(CON_HEX.green)
  })

  it('colors the faction word', () => {
    expect(conSegments(def('word'), line)).toEqual([
      { text: 'a gnoll scowls at you, ', color: CON_HEX.green },
      { text: 'ready to attack', color: BUCKET_COLOR.scowling },
      { text: ' -- You could probably win this fight.', color: CON_HEX.green },
    ])
  })

  it('splits faction and level halves', () => {
    const l = { ...line, text: 'Tiam kindly considers you -- what would you like your tombstone to say?', con: 'red' as const }
    expect(conSegments(def('split'), l)).toEqual([
      { text: 'Tiam kindly considers you', color: BUCKET_COLOR.kindly },
      { text: ' -- what would you like your tombstone to say?', color: CON_HEX.red },
    ])
  })
})
