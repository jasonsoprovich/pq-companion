import { describe, expect, it } from 'vitest'
import {
  compilePronunciations,
  duplicateIndices,
  normalizePronunciation,
  normalizePronunciationField,
  parsePronunciationList,
} from './ttsPronunciations'
import type { TTSPronunciation } from '../types/config'

const row = (text: string, spoken: string, enabled = true): TTSPronunciation => ({ text, spoken, enabled })

describe('compilePronunciations', () => {
  it('is case-insensitive and whole-word only', () => {
    const t = compilePronunciations([row('Vex', 'Vecks')])
    expect(t('vex is up')).toBe('Vecks is up')
    expect(t('Vexing VEX')).toBe('Vexing Vecks')
  })

  it('prefers the longest match', () => {
    const t = compilePronunciations([row('Vex', 'Vecks'), row('Vex Thal', 'Vecks Thall')])
    expect(t('Zone: Vex Thal')).toBe('Zone: Vecks Thall')
  })

  it('handles punctuation inside names', () => {
    const t = compilePronunciations([row('Xi`Geruonask', 'zye geh roo oh nask')])
    expect(t('Xi`Geruonask casts')).toBe('zye geh roo oh nask casts')
    expect(t('Xi`Geruonasks')).toBe('Xi`Geruonasks')
  })

  it('matches across tabs and repeated spaces', () => {
    const t = compilePronunciations([row('Vex Thal', 'Vecks Thall')])
    expect(t('Vex   Thal')).toBe('Vecks Thall')
    expect(t('vex\tthal')).toBe('Vecks Thall')
  })

  it('never re-transforms a replacement', () => {
    const t = compilePronunciations([row('A', 'B'), row('B', 'C')])
    expect(t('A')).toBe('B')
    expect(t('B')).toBe('C')
  })

  it('ignores disabled rows and lets the first duplicate win', () => {
    const t = compilePronunciations([
      row('Cazic', 'off', false),
      row('Cazic', 'Kaz ick'),
      row('cazic  ', 'second'),
    ])
    expect(t('Cazic Thule')).toBe('Kaz ick Thule')
  })

  it('drops words with an empty spoken value', () => {
    const t = compilePronunciations([row('a', '')])
    expect(t('a gnoll is up')).toBe('gnoll is up')
  })

  it('treats regex characters literally', () => {
    const t = compilePronunciations([row('AE (PB)', 'point blank')])
    expect(t('AE (PB) incoming')).toBe('point blank incoming')
    expect(t('AE PB incoming')).toBe('AE PB incoming')
  })

  it('returns text unchanged with no rows', () => {
    expect(compilePronunciations([])('hello')).toBe('hello')
    expect(compilePronunciations(undefined)('hello')).toBe('hello')
  })
})

describe('duplicateIndices', () => {
  it('flags whitespace/case duplicates after the first enabled row', () => {
    const d = duplicateIndices([
      row('Vex Thal', 'a'),
      row('vex   thal', 'b'),
      row('Vex Thal', 'c', false),
    ])
    expect([...d]).toEqual([1])
  })
})

describe('normalizePronunciation (mirrors Go normalizeTTSPronunciations)', () => {
  it('trims and collapses whitespace', () => {
    expect(normalizePronunciation(row('  Vex \t  Thal ', ' Vecks  Thall '))).toEqual(
      row('Vex Thal', 'Vecks Thall'),
    )
  })
  it('drops empty text and keeps empty spoken / disabled', () => {
    expect(normalizePronunciation(row('   ', 'x'))).toBeNull()
    expect(normalizePronunciation(row('a', '', false))).toEqual(row('a', '', false))
  })
  it('caps at 100 code points', () => {
    expect(normalizePronunciationField('é'.repeat(150))).toBe('é'.repeat(100))
    expect(normalizePronunciationField('😀'.repeat(120))).toBe('😀'.repeat(100))
  })
})

describe('parsePronunciationList', () => {
  it('parses lines and reports errors', () => {
    const { rows, errors } = parsePronunciationList(
      '# comment\nVex Thal = Vecks Thall\n\nbad line\n = nothing\na =\n',
    )
    expect(rows).toEqual([row('Vex Thal', 'Vecks Thall'), row('a', '')])
    expect(errors).toHaveLength(2)
  })
})
