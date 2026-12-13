// Phonetic transforms for TTS (GINA/EQNag-style "pronunciations"): a global
// list of text → spoken-as replacements applied to every spoken alert just
// before it is spoken. Pure helpers; wired in services/audio.ts and edited in
// components/settings/TtsPronunciationsSetting.tsx. Storage and the matching
// normalization live in backend config/tts_pronunciations.go.

import type { TTSPronunciation } from '../types/config'

export const MAX_PRONUNCIATIONS = 500
export const MAX_PRONUNCIATION_CHARS = 100

/** Length in code points, matching Go's utf8.RuneCountInString. */
export function codePointLength(s: string): number {
  return [...s].length
}

/**
 * Normalizes one field exactly like the backend's
 * normalizePronunciationField: collapse whitespace runs to one space, trim,
 * cap at MAX_PRONUNCIATION_CHARS code points, then trim again.
 */
export function normalizePronunciationField(s: string): string {
  let out = s.split(/\s+/).filter(Boolean).join(' ')
  const cps = [...out]
  if (cps.length > MAX_PRONUNCIATION_CHARS) {
    out = cps.slice(0, MAX_PRONUNCIATION_CHARS).join('').trim()
  }
  return out
}

/**
 * Normalizes a row, or returns null when it would be dropped (empty text).
 * Matches the backend so what the editor saves is what the backend stores.
 */
export function normalizePronunciation(p: TTSPronunciation): TTSPronunciation | null {
  const text = normalizePronunciationField(p.text)
  if (!text) return null
  return { text, spoken: normalizePronunciationField(p.spoken), enabled: p.enabled }
}

/** The key used for lookup and duplicate detection. */
export function normKey(s: string): string {
  return s.trim().replace(/\s+/g, ' ').toLowerCase()
}

/**
 * Returns the indices of rows ignored as duplicates: an enabled row whose
 * normKey matches an earlier enabled row. The first one wins.
 */
export function duplicateIndices(list: readonly TTSPronunciation[]): Set<number> {
  const seen = new Set<string>()
  const dups = new Set<number>()
  list.forEach((p, i) => {
    if (!p.enabled) return
    const k = normKey(p.text)
    if (!k) return
    if (seen.has(k)) dups.add(i)
    else seen.add(k)
  })
  return dups
}

const identity = (text: string): string => text

function escapeRegExp(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

/**
 * Compiles the list into one transform function. Enabled rows only, longest
 * text first, whole-word and case-insensitive, single pass (a replacement is
 * never transformed again). Inner whitespace in a row's text matches any
 * whitespace run.
 */
export function compilePronunciations(
  list: readonly TTSPronunciation[] | null | undefined,
): (text: string) => string {
  if (!list || list.length === 0) return identity
  const map = new Map<string, string>()
  for (const p of list) {
    if (!p.enabled) continue
    const k = normKey(p.text)
    if (!k || map.has(k)) continue
    map.set(k, p.spoken.trim())
  }
  if (map.size === 0) return identity
  const keys = [...map.keys()].sort(
    (a, b) => codePointLength(b) - codePointLength(a),
  )
  const alternation = keys
    .map((k) => k.split(' ').map(escapeRegExp).join('\\s+'))
    .join('|')
  const re = new RegExp(`(?<![\\p{L}\\p{N}])(?:${alternation})(?![\\p{L}\\p{N}])`, 'giu')
  return (text: string): string => {
    if (!text) return text
    const out = text.replace(re, (m) => map.get(normKey(m)) ?? m)
    // A dropped word can leave doubled spaces; tidy them.
    return out === text ? text : out.replace(/[ \t]{2,}/g, ' ').trim()
  }
}

let cacheKey = ''
let cacheFn: (text: string) => string = identity

/** compilePronunciations memoized on the list's contents. */
export function transformerFor(
  list: readonly TTSPronunciation[] | null | undefined,
): (text: string) => string {
  const key = list && list.length ? JSON.stringify(list) : ''
  if (key !== cacheKey) {
    cacheKey = key
    cacheFn = compilePronunciations(list)
  }
  return cacheFn
}

/**
 * Parses a pasted "text = spoken" list, one per line. Blank lines and lines
 * starting with # are skipped. Returns the rows plus per-line errors.
 */
export function parsePronunciationList(src: string): {
  rows: TTSPronunciation[]
  errors: string[]
} {
  const rows: TTSPronunciation[] = []
  const errors: string[] = []
  src.split(/\r?\n/).forEach((line, i) => {
    const t = line.trim()
    if (!t || t.startsWith('#')) return
    const eq = t.indexOf('=')
    if (eq < 0) {
      errors.push(`Line ${i + 1}: missing "=" (use: text = spoken as)`)
      return
    }
    const row = normalizePronunciation({
      text: t.slice(0, eq),
      spoken: t.slice(eq + 1),
      enabled: true,
    })
    if (!row) {
      errors.push(`Line ${i + 1}: nothing before "="`)
      return
    }
    if (codePointLength(t.slice(0, eq).trim()) > MAX_PRONUNCIATION_CHARS ||
        codePointLength(t.slice(eq + 1).trim()) > MAX_PRONUNCIATION_CHARS) {
      errors.push(`Line ${i + 1}: over ${MAX_PRONUNCIATION_CHARS} characters`)
      return
    }
    rows.push(row)
  })
  if (rows.length > MAX_PRONUNCIATIONS) {
    errors.push(`Too many entries (${rows.length}); the limit is ${MAX_PRONUNCIATIONS}.`)
  }
  return { rows, errors }
}

/** Formats rows as a "text = spoken" list for the paste box. */
export function formatPronunciationList(list: readonly TTSPronunciation[]): string {
  return list.map((p) => `${p.text} = ${p.spoken}`).join('\n')
}
