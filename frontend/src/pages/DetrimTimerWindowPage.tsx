/**
 * DetrimTimerWindowPage — transparent always-on-top overlay showing active
 * detrimental spell timers (debuffs, DoTs, mez, stuns cast on enemies).
 * Renders in a dedicated frameless Electron window; no sidebar or title bar.
 * Shows timers with category in: 'debuff' | 'dot' | 'mez' | 'stun'.
 */
import React, { useCallback, useEffect, useRef, useState } from 'react'
import { Skull, Trash2, Pin, X } from 'lucide-react'
import { useWebSocket } from '../hooks/useWebSocket'
import { useActivePlayerName } from '../hooks/useActivePlayerName'
import { useDisplayThresholds, passesThreshold } from '../hooks/useDisplayThresholds'
import TimerRowControls from '../components/overlays/TimerRowControls'
import { useTimerAppearance, type TimerAppearance } from '../hooks/useTimerAppearance'
import { useOverlayOpacity } from '../hooks/useOverlayOpacity'
import { CollapseToggle, useOverlayCollapse } from '../hooks/useOverlayCollapse'
import { useIdleCollapse } from '../hooks/useIdleCollapse'
import { useFitHeight } from '../hooks/useFitHeight'
import { mobCount, plural, timerSummary } from '../lib/overlaySummaries'
import { useOverlayChromeFade } from '../hooks/useOverlayChromeFade'
import { WSEvent } from '../lib/wsEvents'
import { useOverlayLock } from '../hooks/useOverlayLock'
import { useWindowDrag } from '../hooks/useWindowDrag'
import OverlayLockButton from '../components/OverlayLockButton'
import OverlayMuteButton from '../components/OverlayMuteButton'
import { useOverlayAlertMute } from '../hooks/useOverlayAlertMute'
import { DETRIM_TIMER_ALERTS_KEY } from '../lib/overlayAlertMute'
import { clearTimers, getTimerState, removeTimer } from '../services/api'
import { SpellIcon } from '../components/Icon'
import { fmtRemaining } from '../lib/timeFormat'
import { DetrimSpellControls } from '../components/overlays/DetrimSpellControls'
import { useDetrimSpellOverrides } from '../hooks/useDetrimSpellOverrides'
import type { DetrimOverrideMode, DetrimOverrides } from '../lib/detrimOverrides'
import type { ActiveTimer, TimerCategory, TimerState } from '../types/timer'

// ── Constants ──────────────────────────────────────────────────────────────────

const DETRIM_CATEGORIES = new Set<TimerCategory>(['debuff', 'dot', 'mez', 'stun'])

const CATEGORY_COLORS: Record<TimerCategory, string> = {
  buff: '#22c55e',
  debuff: '#f97316',
  dot: '#ef4444',
  mez: '#a855f7',
  stun: '#eab308',
  ch_chain: '#3b82f6',
  ch_chain_2: '#3b82f6',
  custom: '#38bdf8',
}

// ── Helpers ────────────────────────────────────────────────────────────────────

/**
 * The detrim target — almost always an NPC — is the most useful identifier
 * after the spell name itself, so it's shown inline rather than tucked into
 * an "on …" suffix. Returns an empty string for self-targeted entries (rare
 * for detrimentals) and trigger-driven timers with no target.
 */
function detrimTarget(targetName: string, activePlayer: string): string {
  if (!targetName) return ''
  if (targetName === activePlayer) return ''
  if (targetName === 'You') return ''
  return targetName
}

function barColor(remaining: number, total: number, category: TimerCategory): string {
  if (total <= 0) return CATEGORY_COLORS[category]
  const pct = remaining / total
  if (pct > 0.2) return CATEGORY_COLORS[category]
  return '#ef4444'
}

// ── Timer row ──────────────────────────────────────────────────────────────────

function TimerRow({
  timer,
  activePlayer,
  appearance,
  showRemove,
  overrides,
  setOverride,
}: {
  timer: ActiveTimer
  activePlayer: string
  appearance: TimerAppearance
  showRemove: boolean
  overrides: DetrimOverrides
  setOverride: (spellName: string, mode: DetrimOverrideMode | null) => Promise<void>
}): React.ReactElement {
  const pct =
    timer.duration_seconds > 0
      ? Math.max(0, Math.min(1, timer.remaining_seconds / timer.duration_seconds))
      : 0
  // A per-trigger bar_color (Settings → Triggers) overrides the automatic
  // remaining-time/category color, matching the in-app dashboard preview.
  const color = timer.bar_color || barColor(timer.remaining_seconds, timer.duration_seconds, timer.category)
  const urgent = pct < 0.2
  // Settings → Spell Timers can opt out of the red urgent-text color for
  // legibility; the bold/weight escalation below still applies either way.
  // `color` itself already goes red under 20% via barColor() (it also drives
  // the fill bar and pin icon, which should still redden) — so suppressing
  // just showUrgentColor isn't enough for the countdown digits, which
  // otherwise inherit that same red straight from `color`. timeColor is the
  // countdown-specific override: white while urgent text is suppressed,
  // `color` the rest of the time (never red when not urgent).
  const showUrgentColor = urgent && !appearance.urgentTextWhite
  const timeColor = showUrgentColor ? '#f87171' : urgent ? 'rgba(255,255,255,1)' : color
  const catColor = CATEGORY_COLORS[timer.category]
  const target = detrimTarget(timer.target_name, activePlayer)
  // A same-named mob died elsewhere and the engine can't prove this is the
  // instance that died — see ActiveTimer.MaybeDead. Never auto-removed on
  // evidence this thin; just dimmed and marked so the player can judge for
  // themselves by retargeting.
  const maybeDead = timer.maybe_dead === true

  return (
    <div
      className="timer-row"
      style={{
        position: 'relative',
        padding: `${appearance.rowPadding}px 8px`,
        borderBottom: '1px solid rgba(255,255,255,0.1)',
        overflow: 'hidden',
        flexShrink: 0,
        opacity: maybeDead ? 0.45 : 1,
      }}
      title={maybeDead ? 'A mob with this name died — this may be it. Target it to confirm.' : undefined}
    >
      {/* depleting progress bar, opacity from Settings → Spell Overlays */}
      <div
        style={{
          position: 'absolute',
          left: 0,
          top: 0,
          bottom: 0,
          width: '100%',
          transform: `scaleX(${Math.max(0, pct)})`,
          transformOrigin: 'left',
          backgroundColor: color,
          opacity: appearance.fillOpacity,
          pointerEvents: 'none',
          transition: 'transform 1s linear',
        }}
      />
      {/* left accent line */}
      <div
        style={{
          position: 'absolute',
          left: 0,
          top: 0,
          bottom: 0,
          width: 2,
          backgroundColor: catColor,
          opacity: 0.85,
        }}
      />
      <div
        style={{
          position: 'relative',
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'center',
          gap: 6,
          paddingLeft: 6,
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: 5, minWidth: 0, flex: 1 }}>
          <SpellIcon id={timer.icon} name={timer.spell_name} size={16} loading="eager" />
          {timer.pinned && (
            <Pin size={10} style={{ color, flexShrink: 0 }} fill="currentColor" />
          )}
          <span
            style={{
              fontSize: appearance.nameFontSize,
              color: showUrgentColor ? '#f87171' : 'rgba(255,255,255,1)',
              overflow: 'hidden',
              textOverflow: 'ellipsis',
              whiteSpace: 'nowrap',
              fontWeight: urgent ? 600 : 500,
              textShadow: '0 1px 2px rgba(0,0,0,0.9)',
            }}
          >
            {timer.spell_name}
            {target && (
              <span style={{ color: 'rgba(255,255,255,0.7)', fontWeight: 400 }}>{` — ${maybeDead ? '? ' : ''}${target}${(timer.instances ?? 1) > 1 ? ` ×${timer.instances}` : ''}`}</span>
            )}
          </span>
        </div>
        <span
          style={{
            fontSize: appearance.timeFontSize,
            color: timeColor,
            fontVariantNumeric: 'tabular-nums',
            flexShrink: 0,
            fontWeight: urgent ? 700 : 600,
            textShadow: '0 1px 2px rgba(0,0,0,0.9)',
          }}
        >
          {fmtRemaining(timer.remaining_seconds, appearance.showSeconds)}
        </span>
        {showRemove && (
          <TimerRowControls alwaysShow={appearance.controlsAlwaysShow}>
            <DetrimSpellControls
              timerId={timer.id}
              spellName={timer.spell_name}
              overrides={overrides}
              setOverride={setOverride}
              color="rgba(255,255,255,0.55)"
            />
            <button
              onClick={() => removeTimer(timer.id).catch(() => {})}
              title="Remove this timer"
              style={{
                background: 'none',
                border: 'none',
                cursor: 'pointer',
                padding: 0,
                color: 'rgba(255,255,255,0.55)',
                display: 'flex',
                alignItems: 'center',
                flexShrink: 0,
                lineHeight: 0,
              }}
            >
              <X size={11} />
            </button>
          </TimerRowControls>
        )}
      </div>
    </div>
  )
}

// ── Page ───────────────────────────────────────────────────────────────────────

export default function DetrimTimerWindowPage(): React.ReactElement {
  const opacity = useOverlayOpacity('detrimTimer')
  const { locked, mode, toggleLocked, rootInteractionProps, headerInteractionProps, rowsInteractive } =
    useOverlayLock('detrimTimer')
  const chromeFade = useOverlayChromeFade('detrimTimer', mode === 'display-only')
  // Collapse to title bar.
  const { collapsed, toggleCollapsed, setCollapsed, headerRef, ready: collapseReady } =
    useOverlayCollapse(mode !== 'display-only')
  const onDragMouseDown = useWindowDrag()
  const [state, setState] = useState<TimerState | null>(null)
  const activePlayer = useActivePlayerName()
  const thresholds = useDisplayThresholds()
  const appearance = useTimerAppearance()
  const [alertsEnabled, toggleAlerts] = useOverlayAlertMute(DETRIM_TIMER_ALERTS_KEY)
  const { overrides, setOverride } = useDetrimSpellOverrides()

  useEffect(() => {
    getTimerState().then(setState).catch(() => {})
  }, [])

  const handleMessage = useCallback((msg: { type: string; data: unknown }) => {
    if (msg.type === WSEvent.OverlayTimers) {
      setState(msg.data as TimerState)
    }
  }, [])

  useWebSocket(handleMessage)

  const detrims = (state?.timers ?? [])
    .filter((t) => DETRIM_CATEGORIES.has(t.category))
    .filter((t) => passesThreshold(t, thresholds))

  const collapsedSummary = timerSummary(detrims, (_n, live) => plural(mobCount(live), 'mob'))

  useIdleCollapse({
    key: 'detrimTimer',
    active: collapsedSummary !== null,
    collapsed,
    ready: collapseReady,
    setCollapsed,
    allowed: mode !== 'display-only',
  })
  // Fit height to rows: the rows' own height, for the window to shrink to.
  const rootRef = useRef<HTMLDivElement>(null)
  const listRef = useRef<HTMLDivElement>(null)
  const rowsRef = useRef<HTMLDivElement>(null)
  useFitHeight({
    key: 'detrimTimer',
    collapsed,
    collapseReady,
    rows: detrims.length,
    fromBottom: appearance.stackFromBottom,
    rootRef,
    listRef,
    contentRef: rowsRef,
  })
  // A collapsed window is only its title bar: keep it through the inactive
  // fade while there's something to show, but let an idle one fade too.
  const chrome = chromeFade || (collapsed && collapsedSummary !== null)

  return (
    <div
      ref={rootRef}
      {...rootInteractionProps}
      style={{
        width: '100%',
        height: '100%',
        backgroundColor: `rgba(10,10,12,${chrome ? opacity : 0})`,
        border: `1px solid rgba(255,255,255,${chrome ? 0.12 : 0})`,
        transition: 'background-color 0.4s ease, border-color 0.4s ease',
        borderRadius: 8,
        display: 'flex',
        flexDirection: 'column',
        overflow: 'hidden',
        fontFamily: 'system-ui, -apple-system, sans-serif',
        color: 'rgba(255,255,255,0.9)',
      }}
    >
      {/* ── Drag handle / title bar ─────────────────────────────────────── */}
      <div
        ref={headerRef}
        {...headerInteractionProps}
        onMouseDown={onDragMouseDown}
        className={`overlay-header ${locked ? 'no-drag' : 'drag-region'}`}
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          padding: '5px 8px',
          borderBottom: '1px solid rgba(255,255,255,0.1)',
          backgroundColor: 'rgba(255,255,255,0.04)',
          flexShrink: 0,
          userSelect: 'none',
          // Fade-when-inactive: hide the title bar with the rest of the
          // chrome; pointerEvents off so invisible buttons can't be clicked.
          opacity: chrome ? 1 : 0,
          pointerEvents: chrome ? 'auto' : 'none',
          transition: 'opacity 0.4s ease',
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: 5 }}>
          <Skull size={11} style={{ color: '#ef4444' }} />
          <span style={{ fontSize: 11, fontWeight: 700, color: 'rgba(255,255,255,0.8)' }}>
            Detrimental
          </span>
          {detrims.length > 0 && (
            <span style={{ fontSize: 10, color: 'rgba(255,255,255,0.35)', marginLeft: 2 }}>
              {detrims.length}
            </span>
          )}
        </div>
        <div
          className="no-drag"
          style={{ display: 'flex', alignItems: 'center', gap: 6 }}
        >
          <CollapseToggle collapsed={collapsed} onToggle={toggleCollapsed} summary={collapsedSummary} />
          <button
            onClick={() => clearTimers('detrimental').catch(() => {})}
            title="Clear all active detrimental timers"
            style={{
              display: 'flex',
              alignItems: 'center',
              padding: '1px 5px',
              borderRadius: 3,
              border: '1px solid rgba(255,255,255,0.1)',
              backgroundColor: 'transparent',
              color: 'rgba(255,255,255,0.4)',
              cursor: 'pointer',
              lineHeight: 1,
            }}
          >
            <Trash2 size={11} />
          </button>
          <OverlayMuteButton enabled={alertsEnabled} onToggle={toggleAlerts} />
          <OverlayLockButton locked={locked} onToggle={toggleLocked} />
          <button
            onClick={() => window.electron?.overlay?.closeDetrimTimer()}
            style={{
              fontSize: 11,
              lineHeight: 1,
              padding: '1px 5px',
              borderRadius: 3,
              border: '1px solid rgba(255,255,255,0.1)',
              backgroundColor: 'transparent',
              color: 'rgba(255,255,255,0.4)',
              cursor: 'pointer',
            }}
            title="Close overlay"
          >
            ×
          </button>
        </div>
      </div>

      {/* ── Timer list ───────────────────────────────────────────────────── */}
      {/* display:flex + column so the empty-state child's flex:1 can stretch
          to fill — without this the icon/label clings to the top edge instead
          of centering. */}
      <div
        ref={listRef}
        style={{
          flex: 1,
          overflow: 'auto',
          display: 'flex',
          flexDirection: appearance.stackFromBottom ? 'column-reverse' : 'column',
        }}
      >
        {state === null ? (
          <p
            style={{
              padding: 12,
              fontSize: 11,
              color: 'rgba(255,255,255,0.3)',
              textAlign: 'center',
              margin: 0,
            }}
          >
            Connecting…
          </p>
        ) : detrims.length === 0 ? (
          <div
            style={{
              flex: 1,
              display: 'flex',
              flexDirection: 'column',
              alignItems: 'center',
              justifyContent: 'center',
              gap: 6,
              padding: 16,
              // Idle placeholder — fade with the chrome, it isn't live content.
              opacity: chrome ? 1 : 0,
              transition: 'opacity 0.4s ease',
            }}
          >
            <Skull size={22} style={{ opacity: 0.15, color: '#ef4444' }} />
            <p style={{ fontSize: 11, color: 'rgba(255,255,255,0.25)', margin: 0 }}>
              No active detrimentals
            </p>
          </div>
        ) : (
          // Sized by its rows, not stretched to the window, so Fit height
          // to rows can measure them; same direction as the list.
          <div
            ref={rowsRef}
            style={{
              display: 'flex',
              flexDirection: appearance.stackFromBottom ? 'column-reverse' : 'column',
              flexShrink: 0,
            }}
          >
            {detrims.map((t) => (
              <TimerRow
                key={t.id}
                timer={t}
                activePlayer={activePlayer}
                appearance={appearance}
                showRemove={rowsInteractive}
                overrides={overrides}
                setOverride={setOverride}
              />
            ))}
          </div>
        )}
      </div>
    </div>
  )
}
