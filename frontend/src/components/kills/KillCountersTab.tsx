import React, { useCallback, useEffect, useMemo, useState } from 'react'
import {
  AlertCircle, ArrowDown, ArrowUp, ChevronDown, ChevronRight, ExternalLink,
  Minus, Pencil, Play, Plus, RotateCcw, Square, Trash2, Timer, Sparkles, Info,
} from 'lucide-react'
import {
  createKillCounter, deleteKillCounter, enableKillCounterPresetRows,
  getKillCounterPresets, setKillCounterAuto, updateKillCounter,
} from '../../services/api'
import { fmtClock, nextMilestone, useKillCounters, useNowSecs } from '../../hooks/useKillCounters'
import type {
  KillCounter, KillCounterAlertMode, KillCounterDef, KillCounterPreset,
} from '../../types/kills'
import KillCounterEditor from './KillCounterEditor'
import { ConfirmModal } from '../ConfirmModal'

const ghostBtn: React.CSSProperties = {
  backgroundColor: 'var(--color-surface-2)',
  color: 'var(--color-muted-foreground)',
  border: '1px solid var(--color-border)',
}

const iconBtn: React.CSSProperties = {
  ...ghostBtn,
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'center',
  width: 24,
  height: 24,
  borderRadius: 4,
  cursor: 'pointer',
}

export default function KillCountersTab(): React.ReactElement {
  const k = useKillCounters()
  const [presets, setPresets] = useState<KillCounterPreset[]>([])
  const [editing, setEditing] = useState<KillCounterDef | 'new' | null>(null)
  const [confirming, setConfirming] =
    useState<{ kind: 'reset' | 'delete'; counter: KillCounter } | null>(null)
  const [error, setError] = useState('')
  const anyClock = k.counters.some((c) => c.def.clock && c.clock_started_at > 0)
  const now = useNowSecs(anyClock, k.skewSecs)

  const [expanded, setExpanded] = useState<Set<string>>(new Set())

  const loadPresets = useCallback(() => {
    getKillCounterPresets().then((r) => setPresets(r.presets ?? [])).catch(() => { /* best effort */ })
  }, [])
  useEffect(() => { loadPresets() }, [loadPresets])

  // Built-in rows by preset; hand-made counters listed on their own.
  const builtIn = useMemo(() => {
    const m = new Map<string, KillCounter[]>()
    for (const c of k.counters) {
      if (!c.def.auto || !c.def.preset) continue
      m.set(c.def.preset, [...(m.get(c.def.preset) ?? []), c])
    }
    return m
  }, [k.counters])
  const handMade = useMemo(() => k.counters.filter((c) => !c.def.auto), [k.counters])

  function setSwitches(off: boolean, disabled: string[]) {
    run(() => setKillCounterAuto(off, disabled))
  }
  function togglePreset(key: string, on: boolean) {
    const rest = k.disabledPresets.filter((x) => x !== key)
    setSwitches(k.autoOff, on ? rest : [...rest, key])
  }
  function toggleExpanded(key: string) {
    setExpanded((s) => {
      const n = new Set(s)
      if (n.has(key)) n.delete(key)
      else n.add(key)
      return n
    })
  }

  async function run(fn: () => Promise<unknown>) {
    try {
      const r = await fn()
      if (r && typeof r === 'object' && 'counters' in r) k.apply(r as Parameters<typeof k.apply>[0])
      setError('')
    } catch (e) {
      setError((e as Error).message)
    }
  }

  async function save(def: KillCounterDef | Omit<KillCounterDef, 'id'>): Promise<string | null> {
    try {
      const s = 'id' in def && def.id ? await updateKillCounter(def as KillCounterDef) : await createKillCounter(def)
      k.apply(s)
      setEditing(null)
      return null
    } catch (e) {
      return (e as Error).message
    }
  }

  const err = error || k.error

  return (
    <div className="flex-1 overflow-y-auto p-4 space-y-4">
      <div className="flex items-start gap-2 rounded p-3 text-[11px] leading-relaxed"
        style={{ backgroundColor: 'var(--color-surface-2)', color: 'var(--color-muted-foreground)' }}>
        <Info size={14} className="shrink-0 mt-0.5" style={{ color: 'var(--color-primary)' }} />
        <span>
          Built-in events (raid waves like the Plane of Earth rings) are tracked automatically: they show
          on the <span className="font-medium">Kill Counters</span> overlay once they start in your zone
          and clear when they finish or go quiet for 30 minutes. Your own counters count kills of the
          mobs you list (or every log line matching a pattern). Milestones are called out on the Trigger
          Alerts overlay; for built-in events, by default only while the Kill Counters overlay is open.{' '}
          {k.killSource === 'zeal' ? (
            <>
              Zeal death events are active, so every kill in the zone counts, not just the ones your log
              shows.
            </>
          ) : (
            <>
              Your log only shows kills near you, so a raid count can fall behind. A Zeal build that sends
              death events fixes this automatically.
            </>
          )}{' '}
          <span className="font-medium">Resync lines</span> also correct the count when the server
          announces a known number, like a boss-spawn emote.
        </span>
      </div>

      {err && (
        <div className="flex items-start gap-2 rounded p-3" style={{ backgroundColor: 'var(--color-surface-2)' }}>
          <AlertCircle size={14} style={{ color: 'var(--color-danger)' }} />
          <p className="text-xs" style={{ color: 'var(--color-danger)' }}>{err}</p>
        </div>
      )}

      <div className="flex items-center gap-2 flex-wrap">
        <button onClick={() => setEditing('new')} className="flex items-center gap-1.5 text-xs px-2 py-1 rounded font-medium"
          style={{ backgroundColor: 'var(--color-primary)', color: '#fff', border: '1px solid transparent' }}>
          <Plus size={12} /> New counter
        </button>
        {window.electron?.overlay && (
          <button onClick={() => window.electron.overlay.toggleKillCounter()}
            className="flex items-center gap-1.5 text-xs px-2 py-1 rounded" style={ghostBtn}>
            <ExternalLink size={11} /> Pop out overlay
          </button>
        )}
      </div>

      <section className="rounded" style={{ border: '1px solid var(--color-border)' }}>
        <div className="flex items-center gap-2 px-3 py-2">
          <Sparkles size={13} style={{ color: 'var(--color-primary)' }} />
          <p className="flex-1 text-[11px] font-semibold uppercase tracking-wide" style={{ color: 'var(--color-muted)' }}>
            Built-in events
          </p>
          <label className="flex items-center gap-1.5 text-xs cursor-pointer" style={{ color: 'var(--color-foreground)' }}>
            <input type="checkbox" checked={!k.autoOff}
              onChange={(e) => setSwitches(!e.target.checked, k.disabledPresets)} />
            Track built-in events automatically
          </label>
        </div>
        <div className="flex items-center gap-2 px-3 pb-2 flex-wrap" style={{ opacity: k.autoOff ? 0.55 : 1 }}>
          <span className="text-xs" style={{ color: 'var(--color-foreground)' }}>Milestone alerts</span>
          <select value={k.alertMode} disabled={k.autoOff}
            onChange={(e) => run(() => setKillCounterAuto(k.autoOff, k.disabledPresets,
              e.target.value as KillCounterAlertMode))}
            className="text-xs rounded px-1.5 py-0.5"
            style={{ ...ghostBtn, color: 'var(--color-foreground)' }}>
            <option value="">Only while the Kill Counters overlay is open</option>
            <option value="always">Always</option>
            <option value="off">Off</option>
          </select>
          <span className="text-[11px]" style={{ color: 'var(--color-muted)' }}>
            Text and voice callouts for built-in events. Your own counters use their own alert settings.
          </span>
        </div>
        {presets.map((p) => {
          const rows = builtIn.get(p.key) ?? []
          const on = !k.disabledPresets.includes(p.key)
          const offRows = rows.filter((c) => !c.def.enabled).length
          const live = rows.some((c) => c.active)
          const open = expanded.has(p.key)
          return (
            <div key={p.key} className="border-t" style={{ borderColor: 'var(--color-border)', opacity: k.autoOff ? 0.55 : 1 }}>
              <div className="flex items-center gap-2 px-3 py-1.5">
                <input type="checkbox" checked={on} disabled={k.autoOff}
                  title={on ? 'Tracking: click to turn this event off' : 'Off: click to track this event'}
                  onChange={(e) => togglePreset(p.key, e.target.checked)} />
                <button className="flex-1 min-w-0 flex items-center gap-1.5 text-left" onClick={() => toggleExpanded(p.key)}>
                  {open ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
                  <span className="min-w-0">
                    <span className="text-xs font-semibold" style={{ color: 'var(--color-foreground)' }}>{p.name}</span>
                    <span className="ml-2 text-[11px]" style={{ color: 'var(--color-muted)' }}>{p.zone}</span>
                    {live && (
                      <span className="ml-2 text-[10px] font-semibold px-1.5 rounded"
                        style={{ color: '#22c55e', backgroundColor: 'rgba(34,197,94,0.15)' }}>
                        Under way
                      </span>
                    )}
                  </span>
                </button>
                {on && offRows > 0 && (
                  <>
                    <span className="text-[11px]" style={{ color: 'var(--color-muted)' }}>
                      Partly on ({rows.length - offRows} of {rows.length})
                    </span>
                    <button onClick={() => run(() => enableKillCounterPresetRows(p.key))}
                      className="text-[11px] px-2 py-0.5 rounded shrink-0" style={ghostBtn}>
                      Enable all rows
                    </button>
                  </>
                )}
              </div>
              {open && (
                <div className="px-3 pb-2 space-y-2">
                  <p className="text-[11px]" style={{ color: 'var(--color-muted-foreground)' }}>{p.description}</p>
                  {rows.map((c) => (
                    <CounterCard
                      key={c.def.id}
                      counter={c}
                      now={now}
                      onAct={(body) => k.act(c.def.id, body)}
                      onEdit={() => setEditing(c.def)}
                      onReset={() => setConfirming({ kind: 'reset', counter: c })}
                    />
                  ))}
                </div>
              )}
            </div>
          )
        })}
      </section>

      <div className="space-y-2">
        <p className="text-[11px] font-semibold uppercase tracking-wide" style={{ color: 'var(--color-muted)' }}>
          Your counters
        </p>
        {k.loaded && handMade.length === 0 && (
          <p className="text-xs py-3 text-center" style={{ color: 'var(--color-muted)' }}>
            No counters of your own yet. Use New counter to track anything else.
          </p>
        )}
        {handMade.map((c, i) => (
          <CounterCard
            key={c.def.id}
            counter={c}
            now={now}
            first={i === 0}
            last={i === handMade.length - 1}
            onAct={(body) => k.act(c.def.id, body)}
            onEdit={() => setEditing(c.def)}
            onReset={() => setConfirming({ kind: 'reset', counter: c })}
            onDelete={() => setConfirming({ kind: 'delete', counter: c })}
          />
        ))}
      </div>

      {confirming && (
        <ConfirmModal
          title={confirming.kind === 'reset' ? 'Reset counter' : 'Delete counter'}
          message={confirming.kind === 'reset'
            ? `Reset "${confirming.counter.def.name}" to 0 and stop its clock?`
            : `Delete "${confirming.counter.def.name}"? This can't be undone.`}
          confirmLabel={confirming.kind === 'reset' ? 'Reset' : 'Delete'}
          tone="danger"
          onCancel={() => setConfirming(null)}
          onConfirm={() => {
            const { kind, counter } = confirming
            setConfirming(null)
            if (kind === 'reset') k.act(counter.def.id, { action: 'reset' })
            else run(() => deleteKillCounter(counter.def.id))
          }}
        />
      )}

      {editing && (
        <KillCounterEditor
          initial={editing === 'new' ? null : editing}
          onCancel={() => setEditing(null)}
          onSave={save}
        />
      )}
    </div>
  )
}

function CounterCard({
  counter: c, now, first, last, onAct, onEdit, onReset, onDelete,
}: {
  counter: KillCounter
  now: number
  // Built-in rows can't be moved or deleted (omit these).
  first?: boolean
  last?: boolean
  onAct: (body: Parameters<ReturnType<typeof useKillCounters>['act']>[1]) => void
  onEdit: () => void
  onReset: () => void
  onDelete?: () => void
}): React.ReactElement {
  const [setValue, setSetValue] = useState('')
  const next = nextMilestone(c)
  const milestones = c.def.milestones ?? []
  const goal = c.def.goal || (milestones.length ? milestones[milestones.length - 1].at : 0)
  const clockRunning = !!c.def.clock && c.clock_started_at > 0
  const left = clockRunning && c.def.clock ? c.clock_started_at + c.def.clock.duration_secs - now : 0

  const source = [
    (c.def.mobs?.length ?? 0) > 0 ? `${c.def.mobs!.length} mob name${c.def.mobs!.length === 1 ? '' : 's'}` : '',
    c.def.pattern ? 'line pattern' : '',
  ].filter(Boolean).join(' + ')

  function submitSet() {
    const n = parseInt(setValue, 10)
    if (Number.isFinite(n) && n >= 0) onAct({ action: 'set', value: n })
    setSetValue('')
  }

  return (
    <div className="rounded p-3 space-y-2"
      style={{ backgroundColor: 'var(--color-surface)', border: '1px solid var(--color-border)', opacity: c.effective_enabled ? 1 : 0.6 }}>
      <div className="flex items-center gap-2">
        <input type="checkbox" checked={c.def.enabled} title={c.def.enabled ? 'Counting — click to pause' : 'Paused — click to count'}
          onChange={(e) => onAct({ action: 'enable', enabled: e.target.checked })} />
        <div className="flex-1 min-w-0">
          <p className="text-sm font-semibold truncate" style={{ color: 'var(--color-foreground)' }}>
            {c.def.name}
            {c.def.group && <span className="ml-2 text-[11px] font-normal" style={{ color: 'var(--color-muted)' }}>{c.def.group}</span>}
          </p>
          <p className="text-[11px] truncate" style={{ color: 'var(--color-muted)' }}>
            {source}{c.def.zone ? ` · ${c.def.zone}` : ''}
            {(c.def.syncs?.length ?? 0) > 0 ? ` · ${c.def.syncs!.length} resync line${c.def.syncs!.length === 1 ? '' : 's'}` : ''}
          </p>
        </div>
        <span className="text-xl font-bold tabular-nums" style={{ color: goal > 0 && c.count >= goal ? '#22c55e' : 'var(--color-foreground)' }}>
          {c.count}
          {goal > 0 && <span className="text-xs font-normal" style={{ color: 'var(--color-muted)' }}> / {goal}</span>}
        </span>
      </div>

      {(next || clockRunning || c.def.clock) && (
        <div className="flex items-center gap-3 text-[11px] flex-wrap" style={{ color: 'var(--color-muted-foreground)' }}>
          {next && (
            <span>Next: <span style={{ color: 'var(--color-foreground)' }}>{next.label || next.at}</span> at {next.at} ({next.at - c.count} to go)</span>
          )}
          {c.def.clock && (
            <span className="flex items-center gap-1">
              <Timer size={11} />
              {clockRunning ? (
                <span className="tabular-nums" style={{ color: left < 300 ? 'var(--color-danger)' : 'var(--color-foreground)' }}>
                  {c.def.clock.label || 'Clock'}: {left > 0 ? fmtClock(left) : 'expired'}
                </span>
              ) : (
                <span>{c.def.clock.label || 'Clock'}: not running</span>
              )}
            </span>
          )}
        </div>
      )}

      <div className="flex items-center gap-1.5 flex-wrap">
        <button style={iconBtn} title="Subtract one" onClick={() => onAct({ action: 'adjust', value: -1 })}><Minus size={12} /></button>
        <button style={iconBtn} title="Add one" onClick={() => onAct({ action: 'adjust', value: 1 })}><Plus size={12} /></button>
        <input
          type="text" inputMode="numeric" value={setValue} placeholder="Set…"
          onChange={(e) => setSetValue(e.target.value.replace(/[^0-9]/g, ''))}
          onKeyDown={(e) => { if (e.key === 'Enter') submitSet() }}
          onBlur={() => { if (setValue) submitSet() }}
          className="text-xs rounded px-2 outline-none"
          style={{ ...ghostBtn, color: 'var(--color-foreground)', width: 56, height: 24 }}
          title="Type a number and press Enter to set the count"
        />
        <button style={iconBtn} title="Reset count and clock" onClick={onReset}>
          <RotateCcw size={12} />
        </button>
        {c.def.clock && (
          clockRunning ? (
            <button style={iconBtn} title="Stop the event clock" onClick={() => onAct({ action: 'stop_clock' })}><Square size={11} /></button>
          ) : (
            <button style={iconBtn} title="Start the event clock now" onClick={() => onAct({ action: 'start_clock' })}><Play size={11} /></button>
          )
        )}
        <div className="ml-auto flex items-center gap-1.5">
          {onDelete && (
            <>
              <button style={{ ...iconBtn, opacity: first ? 0.4 : 1 }} disabled={first} title="Move up" onClick={() => onAct({ action: 'move', value: -1 })}><ArrowUp size={12} /></button>
              <button style={{ ...iconBtn, opacity: last ? 0.4 : 1 }} disabled={last} title="Move down" onClick={() => onAct({ action: 'move', value: 1 })}><ArrowDown size={12} /></button>
            </>
          )}
          <button style={iconBtn} title="Edit" onClick={onEdit}><Pencil size={12} /></button>
          {onDelete && (
            <button style={{ ...iconBtn, color: 'var(--color-danger)' }} title="Delete" onClick={onDelete}><Trash2 size={12} /></button>
          )}
        </div>
      </div>
    </div>
  )
}
