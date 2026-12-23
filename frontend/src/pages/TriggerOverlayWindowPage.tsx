/**
 * TriggerOverlayWindowPage — transparent always-on-top overlay that shows
 * trigger alert text when triggers fire. Each alert auto-dismisses after its
 * configured duration. Renders in a dedicated frameless Electron window.
 */
import React, { useCallback, useEffect, useRef, useState } from 'react'
import { Check, ChevronDown, ChevronLeft, ChevronRight, ChevronUp, X } from 'lucide-react'
import { useWebSocket } from '../hooks/useWebSocket'
import { WSEvent } from '../lib/wsEvents'
import type { TriggerFired } from '../types/trigger'
import { alertAllowed } from '../lib/alertGate'
import { postTriggerTestPosition, getActiveTriggerTest, endTriggerTestSession, getConfig } from '../services/api'
import {
  resolveOverlayTextStyle,
  overlayTextShadow,
  overlayFontFamilyCSS,
  overlayAnchorTransform,
  overlayAlignItems,
  toOverlayTextAlign,
  type OverlayTextStyleDefaults,
  type OverlayTextAlign,
} from '../lib/overlayTextStyle'

interface TestAlert {
  testId: string
  text: string
  color: string
  // Resolved glow/font/align from the editor, so the test card is a
  // faithful preview of the alert's final look. Empty glow falls back to
  // the text color (the renderer's own default).
  glowColor: string
  fontFamily: string
  fontSize: number
  align: OverlayTextAlign
  position: { x: number; y: number }
}

interface TriggerTestPayload {
  test_id: string
  text: string
  color: string
  duration_secs: number
  font_size?: number
  glow_color?: string
  font_family?: string
  align?: string
  position?: { x: number; y: number } | null
}

interface AlertEntry {
  id: number
  event: TriggerFired
  expiresAt: number
}

let nextId = 1

// ── Alert card ─────────────────────────────────────────────────────────────────

/** The pinned position of an alert's first overlay_text action, or undefined
 *  when the trigger has none (the common case — pack and imported triggers
 *  never carry one, so they stack at the global default position instead).
 *  Reads the same action AlertCard takes its text and style from. */
function alertPinnedPosition(entry: AlertEntry): { x: number; y: number } | undefined {
  return entry.event.actions.find((a) => a.type === 'overlay_text')?.position ?? undefined
}

function AlertCard({
  entry,
  styleDefaults,
  pinned = false,
  fallbackAlign,
}: {
  entry: AlertEntry
  styleDefaults: OverlayTextStyleDefaults | null
  // Alignment when neither the trigger nor the global default sets one
  // (the built-in 'left' otherwise). See stackFallbackAlign.
  fallbackAlign?: OverlayTextAlign
  // Pinned stacks drop the padding so the text's corner stays on the exact
  // point the user dragged the test card to.
  pinned?: boolean
}): React.ReactElement {
  const [opacity, setOpacity] = useState(1)
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  // Fade out in the last 500 ms of the alert's life.
  useEffect(() => {
    const remaining = entry.expiresAt - Date.now()
    if (remaining <= 0) {
      setOpacity(0)
      return
    }
    const fadeDelay = Math.max(0, remaining - 500)
    timerRef.current = setTimeout(() => setOpacity(0), fadeDelay)
    return () => {
      if (timerRef.current !== null) clearTimeout(timerRef.current)
    }
  }, [entry.expiresAt])

  // Show the first overlay_text action's text, or fall back to trigger name.
  // Style resolves per-action override → global default → built-in look.
  const overlayAction = entry.event.actions.find((a) => a.type === 'overlay_text')
  const text = overlayAction?.text || entry.event.trigger_name
  const style = resolveOverlayTextStyle(overlayAction, styleDefaults)
  const { color, glowColor, fontFamily, fontSize } = style
  const align =
    fallbackAlign && !overlayAction?.align && !styleDefaults?.default_overlay_text_align
      ? fallbackAlign
      : style.align

  // Live trigger alerts render as text-only — no card background or border —
  // so they don't block the gameplay view. A dark text shadow gives enough
  // contrast against any background. The dashed border / hint text only
  // belong to the test card during a positioning session. Placement is the
  // parent stack's job (pinned or default), so a burst cascades downward.
  return (
    <div
      style={{
        transition: 'opacity 0.5s ease',
        opacity,
        pointerEvents: 'none',
        padding: pinned ? 0 : '4px 8px',
        alignSelf: overlayAlignItems(align),
      }}
    >
      <div
        style={{
          fontSize,
          fontWeight: 800,
          letterSpacing: '0.04em',
          color,
          fontFamily: overlayFontFamilyCSS(fontFamily),
          textShadow: overlayTextShadow(glowColor),
          textAlign: align,
          userSelect: 'none',
          whiteSpace: 'nowrap',
        }}
      >
        {text}
      </div>
    </div>
  )
}

// ── Test alert card (draggable) ────────────────────────────────────────────────

interface TestAlertCardProps {
  alert: TestAlert
  onPositionCommit: (position: { x: number; y: number }) => void
  onDone: () => void
  onCancel: () => void
}

// Nudge steps: 1px per arrow click or key press, 10px with Shift. Holding an
// arrow button repeats after NUDGE_HOLD_MS, every NUDGE_REPEAT_MS.
const NUDGE_STEP = 1
const NUDGE_STEP_BIG = 10
const NUDGE_HOLD_MS = 400
const NUDGE_REPEAT_MS = 40

type NudgeDir = 'up' | 'down' | 'left' | 'right'

const NUDGE_DELTA: Record<NudgeDir, { dx: number; dy: number }> = {
  up: { dx: 0, dy: -1 },
  down: { dx: 0, dy: 1 },
  left: { dx: -1, dy: 0 },
  right: { dx: 1, dy: 0 },
}

const NUDGE_KEYS: Record<string, NudgeDir> = {
  ArrowUp: 'up',
  ArrowDown: 'down',
  ArrowLeft: 'left',
  ArrowRight: 'right',
}

// Where each arrow sits: just outside the dashed edge it moves toward, so
// the card's own size (and with it the align anchor) doesn't change.
const NUDGE_BUTTON_PLACE: Record<NudgeDir, React.CSSProperties> = {
  up: { left: '50%', bottom: '100%', transform: 'translate(-50%, -4px)' },
  down: { left: '50%', top: '100%', transform: 'translate(-50%, 4px)' },
  left: { top: '50%', right: '100%', transform: 'translate(-4px, -50%)' },
  right: { top: '50%', left: '100%', transform: 'translate(4px, -50%)' },
}

const NUDGE_ICON: Record<NudgeDir, React.ReactElement> = {
  up: <ChevronUp size={14} />,
  down: <ChevronDown size={14} />,
  left: <ChevronLeft size={14} />,
  right: <ChevronRight size={14} />,
}

/** The positioning card. Drag it, or nudge it with the arrow buttons around
 *  its edges or the keyboard arrow keys (Shift for 10px): a drag can't move
 *  along one axis without drifting on the other. */
function TestAlertCard({ alert, onPositionCommit, onDone, onCancel }: TestAlertCardProps): React.ReactElement {
  const [pos, setPos] = useState(alert.position)
  const posRef = useRef(pos)
  posRef.current = pos
  const dragOffset = useRef<{ dx: number; dy: number } | null>(null)
  const [dragging, setDragging] = useState(false)
  const holdTimer = useRef<ReturnType<typeof setTimeout> | null>(null)
  const repeatTimer = useRef<ReturnType<typeof setInterval> | null>(null)

  useEffect(() => {
    setPos(alert.position)
  }, [alert.testId, alert.position.x, alert.position.y])

  const commitRef = useRef(onPositionCommit)
  commitRef.current = onPositionCommit

  // Moves the card without committing; callers commit when the gesture ends
  // so a held arrow doesn't post a position every 40ms.
  const nudgeBy = useCallback((dir: NudgeDir, big: boolean) => {
    const step = big ? NUDGE_STEP_BIG : NUDGE_STEP
    const { dx, dy } = NUDGE_DELTA[dir]
    const cur = posRef.current
    const next = {
      x: Math.max(0, cur.x + dx * step),
      y: Math.max(0, cur.y + dy * step),
    }
    posRef.current = next
    setPos(next)
  }, [])

  const stopHold = useCallback((commit: boolean) => {
    if (holdTimer.current) clearTimeout(holdTimer.current)
    if (repeatTimer.current) clearInterval(repeatTimer.current)
    const wasHolding = holdTimer.current !== null
    holdTimer.current = null
    repeatTimer.current = null
    if (commit && wasHolding) commitRef.current(posRef.current)
  }, [])

  useEffect(() => () => stopHold(false), [stopHold])

  function startHold(dir: NudgeDir, e: React.PointerEvent<HTMLButtonElement>) {
    if (e.button !== 0) return
    e.preventDefault()
    stopHold(false)
    const big = e.shiftKey
    nudgeBy(dir, big)
    holdTimer.current = setTimeout(() => {
      repeatTimer.current = setInterval(() => nudgeBy(dir, big), NUDGE_REPEAT_MS)
    }, NUDGE_HOLD_MS)
  }

  // Keyboard arrows nudge too, once the overlay has focus (any click on the
  // card gives it focus). Each press commits; key repeat posts at most at
  // the OS repeat rate, which the backend shrugs off.
  useEffect(() => {
    function onKeyDown(e: KeyboardEvent) {
      const dir = NUDGE_KEYS[e.key]
      if (!dir) return
      e.preventDefault()
      nudgeBy(dir, e.shiftKey)
      commitRef.current(posRef.current)
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [nudgeBy])

  function handlePointerDown(e: React.PointerEvent<HTMLDivElement>) {
    // Don't start a drag when the user clicks one of the card's buttons.
    if ((e.target as HTMLElement).closest('button')) return
    e.currentTarget.setPointerCapture(e.pointerId)
    dragOffset.current = { dx: e.clientX - pos.x, dy: e.clientY - pos.y }
    setDragging(true)
  }

  function handlePointerMove(e: React.PointerEvent<HTMLDivElement>) {
    if (!dragOffset.current) return
    const x = Math.max(0, Math.round(e.clientX - dragOffset.current.dx))
    const y = Math.max(0, Math.round(e.clientY - dragOffset.current.dy))
    setPos({ x, y })
  }

  function handlePointerUp(e: React.PointerEvent<HTMLDivElement>) {
    if (!dragOffset.current) return
    try { e.currentTarget.releasePointerCapture(e.pointerId) } catch { /* ignore */ }
    dragOffset.current = null
    setDragging(false)
    onPositionCommit(pos)
  }

  const { color, glowColor, fontFamily, fontSize, align, text } = alert

  return (
    <div
      onPointerDown={handlePointerDown}
      onPointerMove={handlePointerMove}
      onPointerUp={handlePointerUp}
      onPointerCancel={handlePointerUp}
      style={{
        position: 'fixed',
        left: pos.x,
        top: pos.y,
        transform: overlayAnchorTransform(align),
        padding: '10px 14px',
        borderRadius: 6,
        backgroundColor: 'rgba(10,10,12,0.85)',
        border: `2px dashed ${color}`,
        boxShadow: `0 0 12px ${color}55`,
        cursor: dragging ? 'grabbing' : 'grab',
        userSelect: 'none',
        pointerEvents: 'auto',
        zIndex: 50,
      }}
    >
      {(Object.keys(NUDGE_BUTTON_PLACE) as NudgeDir[]).map((dir) => (
        <button
          key={dir}
          type="button"
          onPointerDown={(e) => startHold(dir, e)}
          onPointerUp={() => stopHold(true)}
          onPointerLeave={() => stopHold(true)}
          onPointerCancel={() => stopHold(true)}
          style={{
            position: 'absolute',
            ...NUDGE_BUTTON_PLACE[dir],
            display: 'inline-flex',
            alignItems: 'center',
            justifyContent: 'center',
            width: 22,
            height: 22,
            padding: 0,
            borderRadius: 4,
            backgroundColor: 'rgba(10,10,12,0.85)',
            color: '#fff',
            border: '1px solid rgba(255,255,255,0.3)',
            cursor: 'pointer',
          }}
          title={`Nudge ${dir} 1px (Shift: 10px). Arrow keys work too.`}
        >
          {NUDGE_ICON[dir]}
        </button>
      ))}
      {/* Text styled identically to AlertCard (same shadow/font helpers) so
          the positioning card doubles as a faithful style preview. */}
      <div
        style={{
          fontSize,
          fontWeight: 800,
          letterSpacing: '0.04em',
          color,
          fontFamily: overlayFontFamilyCSS(fontFamily),
          textShadow: overlayTextShadow(glowColor || color),
          textAlign: align,
        }}
      >
        {text || 'Test Overlay'}
      </div>
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'center', gap: 6, marginTop: 6 }}>
        <span style={{ fontSize: 9, color: 'rgba(255,255,255,0.6)', letterSpacing: '0.04em' }}>
          Drag or nudge · {pos.x}, {pos.y}
        </span>
        <button
          type="button"
          onClick={onCancel}
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            gap: 3,
            fontSize: 10,
            padding: '2px 6px',
            borderRadius: 3,
            backgroundColor: 'rgba(255,255,255,0.12)',
            color: '#fff',
            border: '1px solid rgba(255,255,255,0.25)',
            cursor: 'pointer',
            letterSpacing: '0.04em',
          }}
          title="Discard and revert to the previous position (Esc)"
        >
          <X size={10} />
          Cancel
        </button>
        <button
          type="button"
          onClick={onDone}
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            gap: 3,
            fontSize: 10,
            padding: '2px 6px',
            borderRadius: 3,
            backgroundColor: '#16a34a',
            color: '#fff',
            border: 'none',
            cursor: 'pointer',
            letterSpacing: '0.04em',
          }}
          title="Lock in this position and close the positioner"
        >
          <Check size={10} />
          Done
        </button>
      </div>
    </div>
  )
}

// ── Page ───────────────────────────────────────────────────────────────────────

// DEDUP_WINDOW_MS: if the same trigger_id fires again within this window with
// the same matched_line, treat it as a duplicate of the first event and skip.
// Defends against any double-broadcast path we haven't pinned down yet —
// users were seeing stacked "MEZ BROKE!" / "ROOT BROKE!" overlay text on a
// single in-game event. A real trigger never legitimately fires twice for
// the exact same log line at the same instant.
const DEDUP_WINDOW_MS = 750

export default function TriggerOverlayWindowPage(): React.ReactElement {
  const [alerts, setAlerts] = useState<AlertEntry[]>([])
  const [testAlert, setTestAlert] = useState<TestAlert | null>(null)
  // The user's default overlay position (Settings → Preferences). Alerts with
  // no per-trigger pinned position anchor their stack here instead of the
  // centered column. Polled like useAudioPrefs so a Settings save is picked
  // up without restarting the overlay window.
  const [defaultPos, setDefaultPos] = useState<{ x: number; y: number } | null>(null)
  // Ref mirror of defaultPos so the WebSocket/hydrate handlers can read the
  // latest global default without being re-created (and re-subscribing) on
  // every 3s poll. These handlers only fire on user action, by which point the
  // first poll has long resolved.
  const defaultPosRef = useRef<{ x: number; y: number } | null>(null)
  // Global default text style (Settings → Preferences), same poll. Null until
  // the first fetch resolves — alerts render with the built-in look meanwhile.
  const [styleDefaults, setStyleDefaults] = useState<OverlayTextStyleDefaults | null>(null)
  useEffect(() => {
    let cancelled = false
    const fetch = (): void => {
      getConfig()
        .then((c) => {
          if (cancelled) return
          const dp = c.preferences?.default_overlay_position ?? null
          defaultPosRef.current = dp
          setDefaultPos(dp)
          setStyleDefaults({
            default_overlay_text_color: c.preferences?.default_overlay_text_color,
            default_overlay_glow_color: c.preferences?.default_overlay_glow_color,
            default_overlay_font_family: c.preferences?.default_overlay_font_family,
            default_overlay_font_size: c.preferences?.default_overlay_font_size,
            default_overlay_text_align: c.preferences?.default_overlay_text_align,
          })
        })
        .catch(() => {})
    }
    fetch()
    const id = setInterval(fetch, 3000)
    return () => {
      cancelled = true
      clearInterval(id)
    }
  }, [])
  const gcTimer = useRef<ReturnType<typeof setInterval> | null>(null)
  const lastFired = useRef<Map<string, number>>(new Map())
  // Window-local center of the primary monitor, fetched from the main process.
  // The overlay spans the whole virtual desktop, so without this the test card
  // would default to the seam between monitors. Falls back to window center.
  const defaultCenter = useRef<{ x: number; y: number } | null>(null)
  // Each connected display's bounds in window-local coords, fetched from the
  // main process. Used to clamp the card onto a REAL monitor rather than the
  // virtual-desktop bounding rectangle, which can include dead gaps on
  // non-rectangular multi-monitor layouts.
  const displays = useRef<Array<{ x: number; y: number; width: number; height: number }> | null>(null)
  // Mirror of testAlert so end handlers can read it without putting impure side
  // effects inside a state updater (those are double-invoked in dev and have
  // proven fragile here).
  const testAlertRef = useRef<TestAlert | null>(null)
  useEffect(() => {
    testAlertRef.current = testAlert
  }, [testAlert])

  // Clamp a position into the current overlay viewport (the whole virtual
  // desktop) so a position saved on a previous monitor layout — e.g. on a
  // display that's since been unplugged — can't render the card off-screen.
  // Leaves a margin so the card body and its Done button stay reachable.
  const clampToViewport = useCallback((p: { x: number; y: number }): { x: number; y: number } => {
    const CARD_W = 120
    const CARD_H = 60
    const list = displays.current
    if (list && list.length > 0) {
      // Clamp within the display the point already falls on; otherwise snap to
      // the nearest display by center distance. This guarantees the card lands
      // on a real monitor even if the saved position came from a layout (e.g. a
      // since-unplugged display) that maps to a dead gap in the virtual desktop.
      let target = list.find(
        (d) => p.x >= d.x && p.x < d.x + d.width && p.y >= d.y && p.y < d.y + d.height,
      )
      if (!target) {
        let best = Infinity
        for (const d of list) {
          const cx = d.x + d.width / 2
          const cy = d.y + d.height / 2
          const dist = (p.x - cx) ** 2 + (p.y - cy) ** 2
          if (dist < best) {
            best = dist
            target = d
          }
        }
      }
      if (target) {
        const maxX = Math.max(target.x, target.x + target.width - CARD_W)
        const maxY = Math.max(target.y, target.y + target.height - CARD_H)
        return {
          x: Math.min(Math.max(target.x, p.x), maxX),
          y: Math.min(Math.max(target.y, p.y), maxY),
        }
      }
    }
    // Fallback before the display list resolves: clamp to the whole viewport.
    const maxX = Math.max(0, window.innerWidth - CARD_W)
    const maxY = Math.max(0, window.innerHeight - CARD_H)
    return {
      x: Math.min(Math.max(0, p.x), maxX),
      y: Math.min(Math.max(0, p.y), maxY),
    }
  }, [])

  const makeDefaultPos = useCallback((): { x: number; y: number } => {
    const c = defaultCenter.current
    if (c) return { x: Math.max(0, Math.round(c.x - 100)), y: Math.max(0, Math.round(c.y - 40)) }
    // Before the primary-center IPC resolves, fall back to the top-left of the
    // virtual desktop — always on a real monitor. The window *center* maps to
    // the seam between monitors on a multi-display setup, where the card would
    // appear to vanish entirely.
    return { x: 80, y: 80 }
  }, [])

  // Resolve where a positioning-session test card should first appear:
  //   1. an explicit per-trigger pinned position, if the trigger has one;
  //   2. otherwise the user's global default overlay position (Settings →
  //      Preferences) — the same anchor unpinned fired alerts stack from;
  //   3. otherwise the primary-monitor default.
  // Everything is clamped onto a real monitor. Without step 2, a trigger with
  // no pinned position opened its picker centered on the primary display,
  // ignoring the global default the user had just set.
  const resolveStartPos = useCallback(
    (explicit: { x: number; y: number } | null | undefined): { x: number; y: number } => {
      if (explicit) return clampToViewport(explicit)
      const d = defaultPosRef.current
      if (d) return clampToViewport(d)
      return makeDefaultPos()
    },
    [clampToViewport, makeDefaultPos],
  )

  // Garbage-collect expired alerts every 250 ms. Test alerts are sticky and
  // only cleared when the editor ends the positioning session, so they're
  // explicitly excluded from this gc loop.
  useEffect(() => {
    gcTimer.current = setInterval(() => {
      const now = Date.now()
      setAlerts((prev) => {
        const next = prev.filter((a) => now < a.expiresAt + 500)
        // Return the same reference when nothing expired so React bails on the
        // update — otherwise this fires ~14k no-op re-renders/hour in a
        // hidden-but-alive overlay window.
        return next.length === prev.length ? prev : next
      })
      for (const [k, t] of lastFired.current) {
        if (now - t > DEDUP_WINDOW_MS) lastFired.current.delete(k)
      }
    }, 250)
    return () => {
      if (gcTimer.current !== null) clearInterval(gcTimer.current)
    }
  }, [])

  // Drive the overlay window's visibility + input mode from what it currently
  // needs to show:
  //   - positioning session active → 'interactive' (visible, captures the mouse
  //     so the card is draggable; the card carries Done/Cancel since the editor
  //     is behind this always-on-top window)
  //   - live alert(s) only → 'passthrough' (visible but click-through, text-only)
  //   - nothing → 'hidden' (the window is hidden entirely)
  // Hiding when idle is what guarantees the desktop-spanning overlay can never
  // capture input and lock the app out — click-through alone (setIgnoreMouse-
  // Events) proved unreliable on some multi-monitor Windows setups.
  useEffect(() => {
    const mode = testAlert ? 'interactive' : alerts.length > 0 ? 'passthrough' : 'hidden'
    void window.electron?.overlay?.setTriggerMode?.(mode)
  }, [testAlert, alerts.length])

  // Hydrate from the backend on first mount so a positioning session that
  // was started before this overlay window finished loading still shows up.
  // Otherwise the editor's initial trigger:test broadcast is lost to the
  // window-startup race and the user has to click Set Position twice.
  //
  // The primary-monitor center is fetched FIRST so that if we have to fall
  // back to a default position, it lands on the primary display rather than
  // at the virtual-desktop seam.
  useEffect(() => {
    let cancelled = false
    async function init() {
      try {
        const c = await window.electron?.screen?.triggerDefaultCenter()
        if (!cancelled && c) defaultCenter.current = c
      } catch {
        /* fall back to makeDefaultPos's top-left default */
      }
      try {
        const list = await window.electron?.screen?.triggerDisplays()
        if (!cancelled && list && list.length > 0) displays.current = list
      } catch {
        /* fall back to clampToViewport's whole-viewport clamp */
      }
      try {
        const active = await getActiveTriggerTest()
        if (cancelled || !active) return
        const fontSize = active.font_size && active.font_size > 0 ? active.font_size : 20
        setTestAlert((prev) => prev ?? {
          testId: active.test_id,
          text: active.text || '',
          color: active.color || '#ffffff',
          glowColor: active.glow_color || '',
          fontFamily: active.font_family || '',
          fontSize,
          align: toOverlayTextAlign(active.align),
          position: resolveStartPos(active.position),
        })
      } catch {
        /* no active session */
      }
    }
    void init()
    return () => { cancelled = true }
  }, [resolveStartPos])

  const handleMessage = useCallback((msg: { type: string; data: unknown }) => {
    if (msg.type === WSEvent.TriggerFired) {
      const event = msg.data as TriggerFired
      const overlayAction = event.actions.find((a) => a.type === 'overlay_text')
      if (!overlayAction) return
      // Tied to an overlay that may be closed: check, then come back
      // through here without the mark.
      if (event.requires_overlay) {
        void alertAllowed(event).then((ok) => {
          if (ok) handleMessage({ ...msg, data: { ...event, requires_overlay: undefined } })
        })
        return
      }
      const now = Date.now()
      const durationMs = (overlayAction.duration_secs || 5) * 1000
      // Follow-up match in a {repeated} run: refresh the existing alert's
      // text and expiry in place. Skips the line dedup below on purpose —
      // distinct mobs produce identical lines ("a gnoll winces.") and each
      // one must count.
      if ((event.repeat_count ?? 0) > 1) {
        setAlerts((prev) => {
          const idx = prev.findIndex((a) => a.event.trigger_id === event.trigger_id)
          // No live alert left (expired mid-burst) — add a fresh one.
          if (idx < 0) {
            return [{ id: nextId++, event, expiresAt: now + durationMs }, ...prev].slice(0, 8)
          }
          const next = prev.slice()
          next[idx] = { ...prev[idx], event, expiresAt: now + durationMs }
          return next
        })
        return
      }
      // Keyed on what's shown, not which trigger fired it, like the audio
      // dedup: two installed triggers with the same text (an old pack copy
      // next to the shared "Root Broke") show one card, not two.
      const shown = overlayAction.text || event.trigger_name
      const key = `${shown}|${event.matched_line}`
      const prev = lastFired.current.get(key)
      if (prev !== undefined && now - prev < DEDUP_WINDOW_MS) return
      lastFired.current.set(key, now)
      const entry: AlertEntry = {
        id: nextId++,
        event,
        expiresAt: now + durationMs,
      }
      setAlerts((prev) => [entry, ...prev].slice(0, 8))
      return
    }
    if (msg.type === WSEvent.TriggerTest) {
      const data = msg.data as TriggerTestPayload
      const fontSize = data.font_size && data.font_size > 0 ? data.font_size : 20
      setTestAlert({
        testId: data.test_id,
        text: data.text || '',
        color: data.color || '#ffffff',
        glowColor: data.glow_color || '',
        fontFamily: data.font_family || '',
        fontSize,
        align: toOverlayTextAlign(data.align),
        position: resolveStartPos(data.position),
      })
      return
    }
    if (msg.type === WSEvent.TriggerTestSessionEnded) {
      const data = msg.data as { test_id: string }
      const cur = testAlertRef.current
      if (cur && cur.testId === data.test_id) {
        // Session ended from the editor (Done / Escape / unmount). Clearing the
        // card lets the mode effect hide the overlay and restore input/focus.
        setTestAlert(null)
      }
      return
    }
  }, [resolveStartPos])

  useWebSocket(handleMessage)

  const handleTestPositionCommit = useCallback(
    (position: { x: number; y: number }) => {
      if (!testAlert) return
      // Echo locally so the card stays put even if the round-trip is slow.
      setTestAlert((prev) => (prev ? { ...prev, position } : prev))
      void postTriggerTestPosition(testAlert.testId, position).catch(() => {
        // Best-effort; the editor may have closed. Card stays where dropped.
      })
    },
    [testAlert],
  )

  const endSession = useCallback((cancelled: boolean) => {
    const cur = testAlertRef.current
    if (!cur) return
    // Clear the card locally — the mode effect then hides the overlay (or drops
    // it to passthrough if a live alert is up), which restores input and focus.
    // Also tell the backend to end the session; `cancelled` decides whether the
    // editor reverts the position vs keeps the dragged one.
    setTestAlert(null)
    void endTriggerTestSession(cur.testId, cancelled).catch(() => {})
  }, [])

  // The card's Done button confirms (keeps the dragged position).
  const handleTestDone = useCallback(() => endSession(false), [endSession])

  // The main process fires this when the global Escape bail-out is hit — it
  // works even when focus is on a fullscreen game or the card spawned on a
  // monitor the user can't see, which is exactly when the renderer-local Escape
  // handlers can't. Treated as a CANCEL (revert), matching in-window Escape.
  useEffect(() => {
    const off = window.electron?.overlay?.onTriggerEscape?.(() => endSession(true))
    return () => off?.()
  }, [endSession])

  // Escape ends the positioning session from the overlay side too, as a CANCEL
  // (revert). Once the user drags the test card, keyboard focus is on this
  // overlay window rather than the editor, so the editor's own Escape handler
  // can't see the keypress — this guarantees Escape always works as a bail-out.
  useEffect(() => {
    if (!testAlert) return
    function onKeyDown(e: KeyboardEvent) {
      if (e.key === 'Escape') endSession(true)
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [testAlert, endSession])

  // With no default position the stack sits mid-screen, and an alignment
  // nobody set means the classic centered column: each alert centered under
  // the last. The built-in 'left' is an anchor rule for alerts placed at a
  // point; applied here it lined a burst of alerts up on their left edges
  // in the middle of the screen.
  const stackFallbackAlign: OverlayTextAlign | undefined = defaultPos ? undefined : 'center'

  // The global default alignment, resolved once for the stack container.
  // Per-trigger overrides are applied per card inside AlertCard.
  const defaultAlign = styleDefaults?.default_overlay_text_align
    ? resolveOverlayTextStyle(null, styleDefaults).align
    : stackFallbackAlign ?? resolveOverlayTextStyle(null, styleDefaults).align

  // Alerts with a pinned per-trigger position are positioned against the
  // viewport and must not live inside the default stack container (see the
  // comment on the render below). Pinned alerts sharing a point form their
  // own stack there, so a burst (a double backstab, two triggers pinned to
  // the same spot) cascades downward instead of drawing on top of itself.
  // `alerts` is newest-first, so each group is too.
  const pinnedGroups = new Map<string, { pos: { x: number; y: number }; entries: AlertEntry[] }>()
  const stackAlerts: AlertEntry[] = []
  for (const a of alerts) {
    const pos = alertPinnedPosition(a)
    if (!pos) {
      stackAlerts.push(a)
      continue
    }
    const key = `${pos.x},${pos.y}`
    const g = pinnedGroups.get(key)
    if (g) g.entries.push(a)
    else pinnedGroups.set(key, { pos, entries: [a] })
  }

  // The trigger overlay is fully invisible and click-through. The only thing
  // it ever shows is real-fire alerts (text-only, pointer-events:none) and,
  // during a positioning session, a single draggable test card. The "Done"
  // confirmation lives in the editor that opened the session — there's no
  // outer chrome here.
  return (
    <div
      style={{
        width: '100vw',
        height: '100vh',
        display: 'flex',
        flexDirection: 'column',
        overflow: 'hidden',
        fontFamily: 'system-ui, -apple-system, sans-serif',
        backgroundColor: 'transparent',
      }}
    >
      {/* Pinned alerts render position:fixed against the viewport. They are
          rendered OUTSIDE the stack container on purpose: the container may
          carry a CSS transform (the default-position anchor below), and a
          transformed ancestor becomes the containing block for fixed-position
          descendants, which would silently offset every pinned alert.

          Each group is clamped onto the current overlay window (one
          monitor): a position saved under the old desktop-spanning overlay
          — or on a monitor since unplugged — could otherwise render the
          text off-screen. The margins keep the start of the text reachable.
          The anchor transform follows the newest alert's alignment, so a
          lone pinned alert sits exactly where it always has. */}
      {[...pinnedGroups.entries()].map(([key, { pos, entries }]) => {
        const newest = entries[0].event.actions.find((x) => x.type === 'overlay_text')
        const align = resolveOverlayTextStyle(newest, styleDefaults).align
        return (
          <div
            key={key}
            style={{
              position: 'fixed',
              left: Math.min(Math.max(0, pos.x), Math.max(0, window.innerWidth - 40)),
              top: Math.min(Math.max(0, pos.y), Math.max(0, window.innerHeight - 24)),
              transform: overlayAnchorTransform(align),
              display: 'flex',
              flexDirection: 'column',
              alignItems: overlayAlignItems(align),
              gap: 6,
              zIndex: 10,
              pointerEvents: 'none',
            }}
          >
            {entries.map((entry) => (
              <AlertCard
                key={entry.id}
                entry={entry}
                styleDefaults={styleDefaults}
                pinned
              />
            ))}
          </div>
        )
      })}
      <div
        style={
          defaultPos
            ? {
                // Anchor the unpinned-alert stack at the user's default
                // position, clamped onto the current overlay window the same
                // way AlertCard clamps per-trigger positions. The anchor
                // transform makes the default alignment mean the same thing
                // here as it does for a pinned alert (and as it did in the
                // Settings positioning card the user dragged): 'left' grows
                // rightward from the point, 'center' straddles it, 'right'
                // grows leftward. Without it a centered default still grew
                // rightward, which is what read as "stuck on left aligned".
                position: 'fixed',
                left: Math.min(Math.max(0, defaultPos.x), Math.max(0, window.innerWidth - 40)),
                top: Math.min(Math.max(0, defaultPos.y), Math.max(0, window.innerHeight - 24)),
                transform: overlayAnchorTransform(defaultAlign),
                display: 'flex',
                flexDirection: 'column',
                alignItems: overlayAlignItems(defaultAlign),
                gap: 6,
              }
            : {
                // No default position configured: the stack sits in the middle
                // of the screen, as it always has. alignSelf:'center' shrinks
                // the column to its content and centers it — the column must
                // NOT span the viewport, or per-card alignSelf (below) would
                // fling each alert to a screen edge instead of aligning it
                // against its neighbours in the stack.
                flex: 1,
                alignSelf: 'center',
                display: 'flex',
                flexDirection: 'column',
                justifyContent: 'center',
                alignItems: overlayAlignItems(defaultAlign),
                gap: 6,
                padding: stackAlerts.length > 0 ? '8px 8px' : 0,
                overflow: 'hidden',
              }
        }
      >
        {stackAlerts.map((entry) => (
          <AlertCard
            key={entry.id}
            entry={entry}
            styleDefaults={styleDefaults}
            fallbackAlign={stackFallbackAlign}
          />
        ))}
      </div>
      {testAlert && (
        <TestAlertCard
          alert={testAlert}
          onPositionCommit={handleTestPositionCommit}
          onDone={handleTestDone}
          onCancel={() => endSession(true)}
        />
      )}
    </div>
  )
}
