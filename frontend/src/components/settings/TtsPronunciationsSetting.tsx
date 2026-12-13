import React, { useEffect, useMemo, useRef, useState } from 'react'
import { Play, Plus, Square, Trash2 } from 'lucide-react'
import type { TTSPronunciation } from '../../types/config'
import {
  MAX_PRONUNCIATIONS,
  MAX_PRONUNCIATION_CHARS,
  codePointLength,
  compilePronunciations,
  duplicateIndices,
  formatPronunciationList,
  normKey,
  normalizePronunciation,
  parsePronunciationList,
} from '../../lib/ttsPronunciations'
import { speakTextForTest, stopTestPlayback } from '../../services/audio'

/**
 * TtsPronunciationsSetting edits the global phonetic-transform list
 * (Preferences.tts_pronunciations): words every spoken alert says
 * differently, e.g. "Vex Thal" → "Vecks Thall".
 *
 * Settings autosaves 600 ms after any change, so the editor keeps its own
 * draft rows (raw input, trailing spaces and half-typed rows included) and
 * only hands the parent a normalized projection of the complete rows — the
 * exact form the backend stores, so a save never comes back different and
 * never loops. An external change to the saved list (backup restore, another
 * window) that doesn't match the projection resets the drafts.
 */

interface DraftRow extends TTSPronunciation {
  id: number
}

let nextId = 1
const toDrafts = (list: readonly TTSPronunciation[]): DraftRow[] =>
  list.map((p) => ({ ...p, id: nextId++ }))

function project(rows: readonly DraftRow[]): TTSPronunciation[] {
  const out: TTSPronunciation[] = []
  for (const r of rows) {
    const n = normalizePronunciation(r)
    if (n) out.push(n)
  }
  return out
}

const inputStyle: React.CSSProperties = {
  backgroundColor: 'var(--color-surface-2)',
  border: '1px solid var(--color-border)',
  color: 'var(--color-foreground)',
}

const iconBtn: React.CSSProperties = {
  background: 'transparent',
  border: 'none',
  cursor: 'pointer',
  color: 'var(--color-muted-foreground)',
  padding: 2,
}

export default function TtsPronunciationsSetting({
  value,
  defaultVoice,
  rate,
  onChange,
}: {
  value: TTSPronunciation[] | null | undefined
  defaultVoice: string
  rate: number
  onChange: (list: TTSPronunciation[]) => void
}): React.ReactElement {
  const saved = value ?? []
  const [rows, setRows] = useState<DraftRow[]>(() => toDrafts(saved))
  const [playing, setPlaying] = useState<string | null>(null)
  const [testLine, setTestLine] = useState('')
  const [pasteOpen, setPasteOpen] = useState(false)
  const [pasteText, setPasteText] = useState('')
  const [pasteErrors, setPasteErrors] = useState<string[]>([])

  const projection = useMemo(() => project(rows), [rows])
  const projectionKey = JSON.stringify(projection)
  const savedKey = JSON.stringify(saved)

  // Push the projection up when it differs from what's saved.
  const onChangeRef = useRef(onChange)
  onChangeRef.current = onChange
  const lastPushed = useRef(savedKey)
  useEffect(() => {
    if (projectionKey === savedKey) return
    lastPushed.current = projectionKey
    onChangeRef.current(projection)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [projectionKey])

  // An outside change to the saved list replaces the drafts.
  useEffect(() => {
    if (savedKey === projectionKey || savedKey === lastPushed.current) return
    lastPushed.current = savedKey
    setRows(toDrafts(saved))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [savedKey])

  useEffect(() => () => stopTestPlayback(), [])

  const dups = useMemo(() => duplicateIndices(rows), [rows])
  const transform = useMemo(() => compilePronunciations(projection), [projection])
  const rewritten = testLine ? transform(testLine) : ''

  const update = (id: number, patch: Partial<TTSPronunciation>): void => {
    for (const v of [patch.text, patch.spoken]) {
      if (v !== undefined && codePointLength(v) > MAX_PRONUNCIATION_CHARS) return
    }
    setRows((prev) => prev.map((r) => (r.id === id ? { ...r, ...patch } : r)))
  }

  const play = (key: string, text: string, list: TTSPronunciation[]): void => {
    if (playing === key) {
      stopTestPlayback()
      setPlaying(null)
      return
    }
    setPlaying(key)
    speakTextForTest(text, defaultVoice, 1.0, () => {
      setPlaying((p) => (p === key ? null : p))
    }, rate, list)
  }

  const openPaste = (): void => {
    setPasteText(formatPronunciationList(projection))
    setPasteErrors([])
    setPasteOpen(true)
  }

  const applyPaste = (): void => {
    const { rows: parsed, errors } = parsePronunciationList(pasteText)
    if (errors.length) {
      setPasteErrors(errors)
      return
    }
    // Rows that were disabled before stay disabled.
    const disabled = new Set(rows.filter((r) => !r.enabled).map((r) => normKey(r.text)))
    setRows(toDrafts(parsed.map((p) => ({ ...p, enabled: !disabled.has(normKey(p.text)) }))))
    setPasteOpen(false)
  }

  const full = rows.length >= MAX_PRONUNCIATIONS

  return (
    <div className="mt-4">
      <p className="text-sm" style={{ color: 'var(--color-foreground)' }}>
        Pronunciations
      </p>
      <p className="text-xs" style={{ color: 'var(--color-muted-foreground)' }}>
        Words every spoken alert says differently, for every voice. Matches
        whole words, ignoring case, e.g. &ldquo;Vex Thal&rdquo; spoken as
        &ldquo;Vecks Thall&rdquo;. Leave &ldquo;Spoken as&rdquo; blank to skip
        the word entirely.
      </p>

      {rows.length > 0 && (
        <div className="mt-2 flex flex-col gap-1">
          <div className="flex items-center gap-2 text-[10px] uppercase tracking-wide" style={{ color: 'var(--color-muted)' }}>
            <span style={{ width: 16 }} />
            <span className="flex-1">Text</span>
            <span className="flex-1">Spoken as</span>
            <span style={{ width: 44 }} />
          </div>
          {rows.map((r, i) => {
            const incomplete = !r.text.trim()
            const dup = dups.has(i)
            const key = `row-${r.id}`
            return (
              <div key={r.id}>
                <div className="flex items-center gap-2">
                  <input
                    type="checkbox"
                    checked={r.enabled}
                    onChange={(e) => update(r.id, { enabled: e.target.checked })}
                    title={r.enabled ? 'Enabled' : 'Disabled'}
                    style={{ width: 16 }}
                  />
                  <input
                    value={r.text}
                    onChange={(e) => update(r.id, { text: e.target.value })}
                    placeholder="Vex Thal"
                    className="min-w-0 flex-1 rounded px-2 py-1 text-xs outline-none"
                    style={{ ...inputStyle, opacity: r.enabled ? 1 : 0.55 }}
                  />
                  <input
                    value={r.spoken}
                    onChange={(e) => update(r.id, { spoken: e.target.value })}
                    placeholder="(skip word)"
                    className="min-w-0 flex-1 rounded px-2 py-1 text-xs outline-none"
                    style={{ ...inputStyle, opacity: r.enabled ? 1 : 0.55 }}
                  />
                  <button
                    type="button"
                    style={iconBtn}
                    disabled={!r.spoken.trim()}
                    onClick={() => play(key, r.spoken, [])}
                    title="Hear the spoken-as text"
                  >
                    {playing === key ? <Square size={13} /> : <Play size={13} />}
                  </button>
                  <button
                    type="button"
                    style={iconBtn}
                    onClick={() => setRows((prev) => prev.filter((x) => x.id !== r.id))}
                    title="Remove"
                  >
                    <Trash2 size={13} />
                  </button>
                </div>
                {(incomplete || dup) && (
                  <p className="ml-6 text-[10px]" style={{ color: 'var(--color-muted)' }}>
                    {incomplete
                      ? 'Incomplete: enter the text to match. Not saved yet.'
                      : 'Duplicate of an earlier entry: ignored.'}
                  </p>
                )}
              </div>
            )
          })}
        </div>
      )}

      <div className="mt-2 flex flex-wrap items-center gap-2">
        <button
          type="button"
          disabled={full}
          onClick={() => setRows((prev) => [...prev, { id: nextId++, text: '', spoken: '', enabled: true }])}
          className="flex items-center gap-1 rounded px-2 py-1 text-xs"
          style={{ ...inputStyle, cursor: full ? 'not-allowed' : 'pointer', opacity: full ? 0.5 : 1 }}
        >
          <Plus size={12} /> Add
        </button>
        <button
          type="button"
          onClick={() => (pasteOpen ? setPasteOpen(false) : openPaste())}
          className="rounded px-2 py-1 text-xs"
          style={{ ...inputStyle, cursor: 'pointer' }}
          title="Edit the whole list as text, one 'text = spoken as' per line"
        >
          {pasteOpen ? 'Close list' : 'Edit as text'}
        </button>
        <span className="text-[10px]" style={{ color: 'var(--color-muted)' }}>
          {projection.length}/{MAX_PRONUNCIATIONS} · up to {MAX_PRONUNCIATION_CHARS} characters each
        </span>
      </div>

      {pasteOpen && (
        <div className="mt-2">
          <p className="text-[11px]" style={{ color: 'var(--color-muted-foreground)' }}>
            One per line as <code>text = spoken as</code>. Lines starting with
            # are ignored. Applying replaces the list above.
          </p>
          <textarea
            value={pasteText}
            onChange={(e) => setPasteText(e.target.value)}
            rows={6}
            spellCheck={false}
            className="mt-1 w-full rounded px-2 py-1 font-mono text-xs outline-none"
            style={inputStyle}
            placeholder={'Vex Thal = Vecks Thall\nCazic = Kaz ick'}
          />
          {pasteErrors.length > 0 && (
            <ul className="mt-1 text-[11px]" style={{ color: 'var(--color-destructive)' }}>
              {pasteErrors.map((e) => <li key={e}>{e}</li>)}
            </ul>
          )}
          <button
            type="button"
            onClick={applyPaste}
            className="mt-1 rounded px-2 py-1 text-xs"
            style={{
              backgroundColor: 'var(--color-primary)',
              border: '1px solid var(--color-border)',
              color: 'var(--color-background)',
              cursor: 'pointer',
            }}
          >
            Apply list
          </button>
        </div>
      )}

      <div className="mt-3">
        <p className="text-[11px]" style={{ color: 'var(--color-muted-foreground)' }}>
          Test a line
        </p>
        <div className="mt-1 flex items-center gap-2">
          <input
            value={testLine}
            onChange={(e) => setTestLine(e.target.value)}
            placeholder="Cazic Thule is casting in Vex Thal"
            className="min-w-0 flex-1 rounded px-2 py-1 text-xs outline-none"
            style={inputStyle}
          />
          <button
            type="button"
            disabled={!testLine.trim()}
            onClick={() => play('line', testLine, projection)}
            className="shrink-0 rounded px-2 py-1 text-xs"
            style={{
              backgroundColor: 'var(--color-primary)',
              border: '1px solid var(--color-border)',
              color: 'var(--color-background)',
              cursor: testLine.trim() ? 'pointer' : 'not-allowed',
            }}
          >
            {playing === 'line' ? 'Stop' : 'Test'}
          </button>
        </div>
        {testLine && rewritten !== testLine && (
          <p className="mt-1 text-[11px]" style={{ color: 'var(--color-muted-foreground)' }}>
            Spoken as: <span style={{ color: 'var(--color-foreground)' }}>{rewritten || '(nothing)'}</span>
          </p>
        )}
      </div>
    </div>
  )
}
