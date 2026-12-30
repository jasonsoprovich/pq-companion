import React, { useState } from 'react'
import { Check, Copy, Search, X } from 'lucide-react'
import { useEscapeToClose } from '../hooks/useEscapeToClose'
import { useMacroCommands } from '../hooks/useMacroCommands'
import {
  aaCommand,
  canSwapByName,
  canUseByName,
  checkLine,
  disciplineCommand,
  isEmpty,
  itemByNameCommand,
  itemCommand,
  swapByNameCommand,
  swapCommand,
  swapProblem,
  withPause,
} from '../lib/macroCommands'
import type { MacroCommands, MacroCommandSlot } from '../types/zeal'
import { ConfirmModal } from './ConfirmModal'
import { ItemIcon } from './Icon'

type Tab = 'use' | 'swap' | 'aa' | 'disc'

const TABS: { id: Tab; label: string }[] = [
  { id: 'use', label: 'Use item' },
  { id: 'swap', label: 'Swap items' },
  { id: 'aa', label: 'AAs' },
  { id: 'disc', label: 'Disciplines' },
]

const slotKey = (s: MacroCommandSlot): string => `${s.bag}:${s.slot}`

// ── Line check ───────────────────────────────────────────────────────────────

// MacroLineCheck shows what a /useitem or /swap line points at, as of the last
// inventory export, and anything that looks wrong. Renders nothing otherwise.
// Pair it with one InventoryExportNote so the age of the export is visible.
export function MacroLineCheck({
  line,
  data,
}: {
  line: string
  data: MacroCommands | null
}): React.ReactElement | null {
  const check = checkLine(line, data)
  if (!check || (!check.summary && !check.warning)) return null
  return (
    <div className="flex flex-col text-[11px]">
      {check.summary && (
        <span style={{ color: 'var(--color-muted-foreground)' }}>{check.summary}</span>
      )}
      {check.warning && (
        <span style={{ color: 'var(--color-warning, #f59e0b)' }}>{check.warning}</span>
      )}
    </div>
  )
}

export function InventoryExportNote({ data }: { data: MacroCommands | null }): React.ReactElement | null {
  if (!data?.inventory_at) return null
  return (
    <span className="block text-[10px]" style={{ color: 'var(--color-muted)' }}>
      Items are from your inventory export of {new Date(data.inventory_at).toLocaleString()}. It
      updates when you camp or type /outputfile inventory.
    </span>
  )
}

// ── Rows ─────────────────────────────────────────────────────────────────────

function Row({
  title,
  detail,
  icon,
  selected,
  dim,
  disabled,
  onClick,
}: {
  title: string
  detail: string
  icon?: React.ReactNode
  selected: boolean
  dim?: boolean
  disabled?: boolean
  onClick: () => void
}): React.ReactElement {
  return (
    <button
      onClick={onClick}
      disabled={disabled}
      className="flex w-full items-center gap-2.5 border-t px-3 py-1.5 text-left hover:bg-(--color-surface-2) disabled:opacity-40"
      style={{
        borderColor: 'var(--color-border)',
        backgroundColor: selected ? 'var(--color-surface-2)' : undefined,
        boxShadow: selected ? 'inset 2px 0 0 var(--color-primary)' : undefined,
        opacity: dim && !disabled ? 0.6 : undefined,
      }}
    >
      {icon}
      <span className="min-w-0 flex-1">
        <span className="block truncate text-sm" style={{ color: 'var(--color-foreground)' }}>
          {title}
        </span>
        <span className="block text-[11px]" style={{ color: 'var(--color-muted)' }}>
          {detail}
        </span>
      </span>
      {selected && <Check size={14} style={{ color: 'var(--color-primary)' }} />}
    </button>
  )
}

function Note({ children }: { children: React.ReactNode }): React.ReactElement {
  return (
    <p className="px-4 py-6 text-center text-sm" style={{ color: 'var(--color-muted)' }}>
      {children}
    </p>
  )
}

function slotIcon(s: MacroCommandSlot): React.ReactNode {
  return isEmpty(s) ? <span style={{ width: 22 }} /> : <ItemIcon id={s.icon} name={s.name} size={22} />
}

// ── Builder ──────────────────────────────────────────────────────────────────

interface MacroCommandBuilderProps {
  character: string
  // Names to choose from. Omit to stay on `character`.
  characters?: string[]
  // Set when building for a macro line; without it the builder only copies.
  onInsert?: (line: string) => void
  // The line onInsert would overwrite.
  currentLine?: string
  onClose: () => void
}

// MacroCommandBuilder writes one macro line from pickers: /useitem, /swap,
// /alt activate or /discipline, with an optional pause.
export function MacroCommandBuilder({
  character: initialCharacter,
  characters,
  onInsert,
  currentLine = '',
  onClose,
}: MacroCommandBuilderProps): React.ReactElement {
  useEscapeToClose(onClose)
  const [character, setCharacter] = useState(initialCharacter)
  const { data, error } = useMacroCommands(character)
  const [tab, setTab] = useState<Tab>('use')
  const [query, setQuery] = useState('')
  const [pause, setPause] = useState(0)
  // The line last copied, so the button resets when the selection changes.
  const [copiedLine, setCopiedLine] = useState<string | null>(null)
  const [confirming, setConfirming] = useState(false)

  const [useKey, setUseKey] = useState<string | null>(null)
  const [useByName, setUseByName] = useState(false)
  const [swapKeys, setSwapKeys] = useState<[string | null, string | null]>([null, null])
  const [swapSide, setSwapSide] = useState<0 | 1>(0)
  const [swapByName, setSwapByName] = useState(false)
  const [aaId, setAaId] = useState<number | null>(null)
  const [keyword, setKeyword] = useState<string | null>(null)

  const find = (key: string | null): MacroCommandSlot | undefined =>
    data?.slots.find((s) => slotKey(s) === key)
  const useSlot = find(useKey)
  const swapA = find(swapKeys[0])
  const swapB = find(swapKeys[1])
  const useNameOk = !!data && !!useSlot && canUseByName(data, useSlot)
  const swapNameOk = !!data && !!swapB && canSwapByName(data, swapB)

  let command = ''
  if (tab === 'use' && useSlot) {
    command = useByName && useNameOk ? itemByNameCommand(useSlot.name) : itemCommand(useSlot)
  } else if (tab === 'swap' && swapA && swapB) {
    command = swapByName && swapNameOk ? swapByNameCommand(swapA, swapB.name) : swapCommand(swapA, swapB)
  } else if (tab === 'aa' && aaId !== null) {
    command = aaCommand(aaId)
  } else if (tab === 'disc' && keyword) {
    command = disciplineCommand(keyword)
  }
  const line = withPause(command, pause)
  const copied = line !== '' && copiedLine === line

  function switchCharacter(name: string): void {
    setCharacter(name)
    setUseKey(null)
    setSwapKeys([null, null])
    setSwapSide(0)
    setAaId(null)
    setKeyword(null)
  }

  function pickSwap(s: MacroCommandSlot): void {
    const key = slotKey(s)
    if (swapSide === 0) {
      setSwapKeys([key, null])
      setSwapSide(1)
    } else {
      setSwapKeys([swapKeys[0], key])
    }
  }

  function copy(): void {
    navigator.clipboard
      ?.writeText(line)
      .then(() => {
        setCopiedLine(line)
        window.setTimeout(() => setCopiedLine(null), 1500)
      })
      .catch(() => {})
  }

  const q = query.trim().toLowerCase()
  const matches = (...text: string[]): boolean => !q || text.some((t) => t.toLowerCase().includes(q))

  function renderList(d: MacroCommands): React.ReactNode {
    if (tab === 'use' || tab === 'swap') {
      if (!d.inventory_at) {
        return (
          <Note>
            No inventory export found for {character}. Type <code>/outputfile inventory</code> in
            game, or turn on Export on camp in Zeal, then reopen this.
          </Note>
        )
      }
      const wornNote = !d.worn_known && (
        <p className="px-3 py-2 text-[11px]" style={{ color: 'var(--color-warning, #f59e0b)' }}>
          The worn slots in this export couldn&rsquo;t be read, so only bags are listed.
        </p>
      )
      const swapBlock = (s: MacroCommandSlot): string | null => {
        if (swapSide === 1 && swapA) return swapProblem(d, swapA, s)
        return isEmpty(s) || s.swappable ? null : 'Bags and books can’t be swapped'
      }
      const rows =
        tab === 'use'
          ? d.slots.filter((s) => s.click !== '' && matches(s.name, s.click, s.label))
          : d.slots
              .filter((s) => matches(s.name, s.label))
              // Items that work first, then empty slots, then what can't be picked.
              .map((s) => ({ s, rank: swapBlock(s) !== null ? 2 : isEmpty(s) ? 1 : 0 }))
              .sort((a, b) => a.rank - b.rank)
              .map(({ s }) => s)
      return (
        <>
          {wornNote}
          {rows.length === 0 && (
            <Note>{q ? 'Nothing matches that search.' : 'No clickable items in this export.'}</Note>
          )}
          {rows.map((s) => {
            const key = slotKey(s)
            if (tab === 'use') {
              return (
                <Row
                  key={key}
                  title={s.name}
                  detail={`${s.label} · ${s.click}${s.click_blocked ? ` · ${s.click_blocked}` : ''}`}
                  icon={slotIcon(s)}
                  selected={useKey === key}
                  dim={s.click_blocked !== ''}
                  onClick={() => setUseKey(key)}
                />
              )
            }
            const problem = swapBlock(s)
            return (
              <Row
                key={key}
                title={isEmpty(s) ? '(empty)' : s.name}
                detail={problem ? `${s.label} · ${problem}` : s.label}
                icon={slotIcon(s)}
                selected={swapKeys[swapSide] === key}
                dim={isEmpty(s)}
                disabled={problem !== null}
                onClick={() => pickSwap(s)}
              />
            )
          })}
        </>
      )
    }
    if (!d.class_known) {
      return (
        <Note>
          PQ Companion doesn&rsquo;t know {character}&rsquo;s class yet. Set it on the Active
          Characters page.
        </Note>
      )
    }
    if (tab === 'aa') {
      const rows = d.aas
        .filter((a) => matches(a.name))
        .sort((a, b) => Number(b.trained) - Number(a.trained))
      if (rows.length === 0) return <Note>{q ? 'Nothing matches that search.' : 'No activated AAs for this class.'}</Note>
      return rows.map((a) => (
        <Row
          key={a.id}
          title={a.name}
          detail={a.trained ? 'Trained' : 'Not trained, as of your last export'}
          selected={aaId === a.id}
          dim={!a.trained}
          onClick={() => setAaId(a.id)}
        />
      ))
    }
    const rows = d.disciplines.filter((x) => matches(x.name, x.keyword))
    if (rows.length === 0) return <Note>{q ? 'Nothing matches that search.' : 'This class has no disciplines.'}</Note>
    return rows.map((x) => (
      <Row
        key={x.keyword}
        title={x.name}
        detail={`Level ${x.level}`}
        selected={keyword === x.keyword}
        dim={!x.usable}
        onClick={() => setKeyword(x.keyword)}
      />
    ))
  }

  const fieldStyle = {
    backgroundColor: 'var(--color-surface-2)',
    border: '1px solid var(--color-border)',
    color: 'var(--color-foreground)',
  }

  return (
    // Stop the click here: this can sit inside the button editor, whose own
    // backdrop would otherwise close too.
    <div
      className="fixed inset-0 flex items-center justify-center p-4"
      style={{ backgroundColor: 'rgba(0,0,0,0.6)', zIndex: 1000 }}
      onClick={(e) => {
        e.stopPropagation()
        onClose()
      }}
    >
      <div
        className="flex h-[80vh] w-full max-w-xl flex-col overflow-hidden rounded-lg border"
        style={{ backgroundColor: 'var(--color-surface)', borderColor: 'var(--color-primary)' }}
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center gap-2 border-b px-3 py-2" style={{ borderColor: 'var(--color-border)' }}>
          <span className="flex-1 text-sm font-medium" style={{ color: 'var(--color-foreground)' }}>
            Command builder
          </span>
          {characters && characters.length > 0 ? (
            <select
              value={character}
              onChange={(e) => switchCharacter(e.target.value)}
              aria-label="Character"
              className="rounded px-2 py-1 text-xs outline-none"
              style={fieldStyle}
            >
              {characters.map((n) => (
                <option key={n} value={n}>{n}</option>
              ))}
            </select>
          ) : (
            <span className="text-xs" style={{ color: 'var(--color-muted)' }}>{character}</span>
          )}
          <button onClick={onClose} title="Close" style={{ color: 'var(--color-muted-foreground)' }}>
            <X size={16} />
          </button>
        </div>

        <div className="flex items-center gap-1 border-b px-3 py-2" style={{ borderColor: 'var(--color-border)' }}>
          {TABS.map((t) => (
            <button
              key={t.id}
              onClick={() => setTab(t.id)}
              className="rounded px-2.5 py-1 text-xs font-medium"
              style={{
                backgroundColor: tab === t.id ? 'var(--color-primary)' : 'var(--color-surface-2)',
                color: tab === t.id ? 'var(--color-background)' : 'var(--color-muted-foreground)',
              }}
            >
              {t.label}
            </button>
          ))}
          <div className="ml-2 flex min-w-0 flex-1 items-center gap-1.5 rounded px-2 py-1" style={fieldStyle}>
            <Search size={12} className="shrink-0" style={{ color: 'var(--color-muted)' }} />
            <input
              type="text"
              autoFocus
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Search…"
              className="w-full min-w-0 bg-transparent text-xs outline-none"
            />
          </div>
        </div>

        {tab === 'swap' && data?.inventory_at && (
          <div className="flex gap-2 border-b px-3 py-2" style={{ borderColor: 'var(--color-border)' }}>
            {([0, 1] as const).map((side) => {
              const s = side === 0 ? swapA : swapB
              return (
                <button
                  key={side}
                  onClick={() => setSwapSide(side)}
                  disabled={side === 1 && !swapA}
                  className="min-w-0 flex-1 rounded px-2 py-1 text-left disabled:opacity-40"
                  style={{
                    ...fieldStyle,
                    borderColor: swapSide === side ? 'var(--color-primary)' : 'var(--color-border)',
                  }}
                >
                  <span className="block text-[10px]" style={{ color: 'var(--color-muted)' }}>
                    {side === 0 ? 'First slot' : 'Swap with'}{s ? `: ${s.label}` : ''}
                  </span>
                  <span className="block truncate text-xs">
                    {s ? (isEmpty(s) ? '(empty)' : s.name) : 'Pick from the list'}
                  </span>
                </button>
              )
            })}
          </div>
        )}

        {/* Keyed so each list starts at its top. */}
        <div key={`${character}:${tab}:${swapSide}`} className="min-h-0 flex-1 overflow-y-auto">
          {error && <Note>Couldn&rsquo;t load {character}: {error}</Note>}
          {!error && !character && <Note>No character to build for yet.</Note>}
          {!error && character && !data && <Note>Loading…</Note>}
          {data && renderList(data)}
        </div>

        <div className="flex flex-col gap-2 border-t px-3 py-2" style={{ borderColor: 'var(--color-border)' }}>
          {tab === 'use' && useSlot && (
            <label className="flex items-center gap-1.5 text-xs" style={{ color: 'var(--color-foreground)' }}>
              <input
                type="checkbox"
                checked={useByName && useNameOk}
                disabled={!useNameOk}
                onChange={(e) => setUseByName(e.target.checked)}
              />
              Find it by name, wherever it is
              {!useNameOk && (
                <span style={{ color: 'var(--color-muted)' }}>
                  (not available: Zeal wouldn&rsquo;t find this one by name)
                </span>
              )}
            </label>
          )}
          {tab === 'use' && useSlot && useSlot.bag > 0 && (
            <span className="text-[11px]" style={{ color: 'var(--color-muted)' }}>
              Items inside bags need Zeal&rsquo;s click from inventory option turned on.
            </span>
          )}
          {tab === 'swap' && swapB && (
            <div className="flex flex-col gap-1 text-xs" style={{ color: 'var(--color-foreground)' }}>
              <label className="flex items-center gap-1.5">
                <input
                  type="radio"
                  checked={!(swapByName && swapNameOk)}
                  onChange={() => setSwapByName(false)}
                />
                Swap back and forth between these two slots
              </label>
              <label className="flex items-center gap-1.5" style={{ opacity: swapNameOk ? 1 : 0.5 }}>
                <input
                  type="radio"
                  checked={swapByName && swapNameOk}
                  disabled={!swapNameOk}
                  onChange={() => setSwapByName(true)}
                />
                {swapNameOk
                  ? `Find ${swapB.name} by name in your bags${swapA && swapA.bag === 0 && swapA.slot <= 20 ? ' (won’t swap back)' : ''}`
                  : 'Find by name (only for an item in your bags with a unique name)'}
              </label>
            </div>
          )}
          <label className="flex items-center gap-2 text-xs" style={{ color: 'var(--color-foreground)' }}>
            Pause after this line
            <input
              type="number"
              min={0}
              max={600}
              value={pause}
              onChange={(e) => setPause(Math.max(0, Math.min(600, Math.round(Number(e.target.value) || 0))))}
              className="w-16 rounded px-2 py-0.5 outline-none"
              style={fieldStyle}
            />
            <span style={{ color: 'var(--color-muted)' }}>tenths of a second ({pause / 10} sec)</span>
          </label>
          <code
            className="rounded px-2 py-1.5 text-xs"
            style={{ ...fieldStyle, color: line ? 'var(--color-foreground)' : 'var(--color-muted)' }}
          >
            {line || 'Pick something to build a command'}
          </code>
          <MacroLineCheck line={line} data={data} />
          {(tab === 'use' || tab === 'swap') && <InventoryExportNote data={data} />}
          <div className="flex justify-end gap-2">
            <button
              onClick={copy}
              disabled={!line}
              className="flex items-center gap-1 rounded px-3 py-1 text-xs disabled:opacity-40"
              style={{ border: '1px solid var(--color-border)', color: 'var(--color-foreground)' }}
            >
              {copied ? <Check size={12} /> : <Copy size={12} />} {copied ? 'Copied' : 'Copy'}
            </button>
            {onInsert && (
              <button
                onClick={() => (currentLine.trim() ? setConfirming(true) : onInsert(line))}
                disabled={!line}
                className="rounded px-3 py-1 text-xs font-medium disabled:opacity-40"
                style={{ backgroundColor: 'var(--color-primary)', color: 'var(--color-primary-foreground, #fff)' }}
              >
                Insert
              </button>
            )}
          </div>
        </div>
        {confirming && onInsert && (
          <ConfirmModal
            title="Replace this line?"
            message={<>This line already has <code>{currentLine}</code>. Replace it with <code>{line}</code>?</>}
            confirmLabel="Replace"
            onConfirm={() => onInsert(line)}
            onCancel={() => setConfirming(false)}
          />
        )}
      </div>
    </div>
  )
}
