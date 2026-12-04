import { useCallback, useEffect, useRef, useState } from 'react'
import type { MouseEventHandler } from 'react'
import { getConfig } from '../services/api'
import { resolveLockedMode } from '../lib/overlays'
import type { OverlayName, LockedMode } from '../lib/overlays'
import { useOverlayPositionMode } from './useOverlayPositionMode'
import { useOverlayStack } from './overlayStackContext'

const MODE_POLL_INTERVAL = 3000

// The marker attribute tags the element that captures the mouse while the
// overlay is locked (see the cursor watch below). The handler keys stay
// optional for callers that chain their own hover logic onto the bundle.
export type InteractionProps = {
  'data-overlay-hot'?: ''
  onMouseEnter?: MouseEventHandler
  onMouseLeave?: MouseEventHandler
}

const HOT = { 'data-overlay-hot': '' } as const

// Dispatched on window for every cursor report while locked, so the chrome
// fade can treat it like a mouse move (real moves don't reach a click-through
// window). A CustomEvent whose detail is the point in CSS px, or null when
// the cursor left the window.
export const OVERLAY_CURSOR_EVENT = 'pqc-overlay-cursor'


/**
 * Manages an overlay popout window's lock state and its user-selectable
 * locked behaviour.
 *
 * Unlocked (default): the window is fully interactive — drag the header to
 * move, drag edges to resize, all controls clickable.
 *
 * Locked: the window passes mouse events through to the game underneath via
 * Electron's setIgnoreMouseEvents. Click-through is a single window-global
 * flag, so a region can't be both passthrough AND interactive at once — it's
 * time-multiplexed by cursor position. A click-through window gets no mouse
 * events of its own, so the main process watches the cursor and reports it
 * (see 'overlay:cursor-watch'); the hook hit-tests each report against the
 * element tagged data-overlay-hot. Electron's forward:true can't be relied on
 * for this: it never reaches windows opened by the shared overlay host.
 * Move/resize stay disabled while locked (drag gated by the no-drag class,
 * resize turned off in the main process).
 *
 * Which region re-enables interaction on hover depends on the per-overlay
 * `overlay_locked_modes` preference (see lib/overlays.ts):
 *   "interactive"  — the WHOLE overlay goes interactive on hover, so the
 *                    scrollable list and per-row controls work (issue #127).
 *   "clickthrough" — only the HEADER goes interactive on hover; the body
 *                    stays click-through so clicks reach the game.
 *   "display-only" — nothing re-enables interaction; the title bar is hidden
 *                    (via the `overlay-hide-header` document class) so the
 *                    overlay never captures the mouse. A pure HUD.
 *
 * The hook hands each page two prop bundles to spread — `rootInteractionProps`
 * onto the root container and `headerInteractionProps` onto the title bar —
 * and puts the hot-region marker on exactly one of them based on the mode.
 *
 * The global "Position overlays" mode (useOverlayPositionMode) overrides all of
 * this: the main process makes every overlay interactive, so the hover toggling
 * is suspended (it would fight the main process) and the hidden title bar is
 * revealed so the overlay can be dragged and unlocked.
 *
 * Lock state is persisted per overlay in the main process; the mode is polled
 * from the app config (same cadence as overlay opacity).
 */
type OverlayLockResult = {
  locked: boolean
  mode: LockedMode
  toggleLocked: () => void
  rootInteractionProps: InteractionProps
  headerInteractionProps: InteractionProps
  rowsInteractive: boolean
}

// Inside a stack the stack window owns the lock and click-through; the page
// gets its values with no hover handlers of its own. (Stack membership never
// changes for a mounted page, so the hook order is stable.)
export function useOverlayLock(name: OverlayName): OverlayLockResult {
  const stack = useOverlayStack()
  if (stack) return { ...stack.lock, rootInteractionProps: {}, headerInteractionProps: {} }
  return useWindowOverlayLock(name)
}

function useWindowOverlayLock(name: OverlayName): OverlayLockResult {
  const [locked, setLocked] = useState(false)
  const [mode, setMode] = useState<LockedMode>('interactive')
  const positionMode = useOverlayPositionMode()
  // Per-overlay "Move" (placing) mode — this window only. Replaces the old
  // global position toggle for arranging a single overlay (incl. a chromeless
  // Display-only HUD). Treated like positionMode below: reveal the header,
  // suspend hover toggling, and force the window interactive so it's draggable.
  const placing = useOverlayPlacingSelf()
  // Either form of positioning suspends the normal lock behaviour.
  const positioning = positionMode || placing
  // Always-current lock value for the display-only restore effect below, so it
  // can read the lock state without re-running on every lock toggle.
  const lockedRef = useRef(locked)
  lockedRef.current = locked

  useEffect(() => {
    let cancelled = false
    window.electron?.overlay?.getLocked().then((value) => {
      if (!cancelled) setLocked(value)
    }).catch(() => {})
    // The main process can clear the lock from outside this window (a position
    // reset auto-unlocks the overlay so a stuck off-screen window is movable
    // again). Subscribe so the padlock button reflects that without a reload.
    const off = window.electron?.overlay?.onLockChanged?.((value) => {
      if (!cancelled) setLocked(value)
    })
    return () => {
      cancelled = true
      off?.()
    }
  }, [])

  // Poll the config for this overlay's mode so a settings change is picked up
  // live, mirroring useOverlayOpacity.
  useEffect(() => {
    let cancelled = false
    const fetch = (): void => {
      getConfig()
        .then((c) => {
          if (!cancelled) {
            setMode(resolveLockedMode(c.preferences.overlay_locked_modes, name))
          }
        })
        .catch(() => {})
    }
    fetch()
    const id = setInterval(fetch, MODE_POLL_INTERVAL)
    return () => { cancelled = true; clearInterval(id) }
  }, [name])

  const toggleLocked = useCallback(() => {
    setLocked((prev) => {
      const next = !prev
      // setLocked in the main process applies setIgnoreMouseEvents(next) to
      // sync the window state. When locking, the cursor watch below starts
      // right after and finds the cursor still on the header (the lock button
      // was just clicked), so the header turns interactive again within one
      // poll.
      window.electron?.overlay?.setLocked(next)?.catch(() => {})
      return next
    })
  }, [])

  // Hide the title bar entirely while a display-only overlay is "set" — but not
  // while positioning, when it must be visible to grab. The class lives on the
  // document so a single CSS rule can hide every overlay header (see index.css).
  useEffect(() => {
    const hide = mode === 'display-only' && !positioning
    const root = document.documentElement
    root.classList.toggle('overlay-hide-header', hide)
    return () => root.classList.remove('overlay-hide-header')
  }, [mode, positioning])

  // While THIS overlay is in "Move" mode: force it interactive (so a
  // Display-only / locked overlay becomes draggable), mark it with an outline,
  // and inject a "Drag to place / Done" banner. On exit, restore the input
  // state implied by the current mode/lock. Bounds persist automatically via
  // the main process's move listener, so there's nothing to save here.
  useEffect(() => {
    if (!placing) return
    window.electron?.overlay?.setIgnoreMouseEvents(false)
    const root = document.documentElement
    root.classList.add('overlay-placing')

    const banner = document.createElement('div')
    banner.className = 'overlay-placing-banner drag-region'
    const label = document.createElement('span')
    label.textContent = 'Drag to place'
    const done = document.createElement('button')
    done.textContent = 'Done'
    done.className = 'overlay-placing-done no-drag'
    done.onclick = () => { window.electron?.overlay?.placeDoneSelf?.() }
    banner.append(label, done)
    document.body.appendChild(banner)

    return () => {
      root.classList.remove('overlay-placing')
      banner.remove()
      // Restore the base input state for the current mode (display-only stays
      // click-through; otherwise follow the lock flag).
      const passthrough = mode === 'display-only' ? true : lockedRef.current
      window.electron?.overlay?.setIgnoreMouseEvents(passthrough)
    }
  }, [placing, mode])

  // Display-only forces full click-through regardless of the lock flag (a pure
  // HUD must never capture), so it works even if the user never locked it. We
  // only act on entering/leaving display-only (not on every lock toggle, which
  // the main process and toggleLocked already handle) to avoid fighting the
  // "re-assert interactive after locking" logic for the other modes. While
  // positioning, the main process owns input state, so stay out of its way.
  const wasDisplayOnly = useRef(false)
  useEffect(() => {
    if (positioning) return
    const isDisplayOnly = mode === 'display-only'
    if (isDisplayOnly) {
      window.electron?.overlay?.setIgnoreMouseEvents(true)
    } else if (wasDisplayOnly.current) {
      // Just left display-only — restore the lock-based base state.
      window.electron?.overlay?.setIgnoreMouseEvents(lockedRef.current)
    }
    wasDisplayOnly.current = isDisplayOnly
  }, [mode, positioning])

  // In "interactive" mode the whole root is the hot region; in "clickthrough"
  // mode only the header is. "display-only" marks neither, so the overlay
  // stays fully click-through. While positioning, the main process owns input
  // state, so the hover toggling is suspended to avoid fighting it.
  const active = !positioning
  const rootInteractionProps: InteractionProps = active && mode === 'interactive' ? HOT : {}
  const headerInteractionProps: InteractionProps = active && mode === 'clickthrough' ? HOT : {}

  // While locked (and not positioning or display-only), follow the cursor the
  // main process reports: over a hot element → interactive, anywhere else or
  // outside the window → click-through. Only state changes are sent.
  const watching = locked && active && mode !== 'display-only'
  useEffect(() => {
    if (!watching) return
    const api = window.electron?.overlay
    if (!api?.watchCursor || !api.onCursor) return
    let ignoring: boolean | null = null
    const apply = (ignore: boolean): void => {
      if (ignoring === ignore) return
      ignoring = ignore
      api.setIgnoreMouseEvents(ignore).catch(() => {})
    }
    const off = api.onCursor((pt) => {
      if (!pt) {
        apply(true)
        window.dispatchEvent(new CustomEvent(OVERLAY_CURSOR_EVENT, { detail: null }))
        return
      }
      window.dispatchEvent(new CustomEvent(OVERLAY_CURSOR_EVENT, { detail: pt }))
      const el = document.elementFromPoint(pt.x, pt.y)
      apply(!el?.closest('[data-overlay-hot]'))
    })
    api.watchCursor(true).catch(() => {})
    return () => {
      off()
      api.watchCursor?.(false).catch(() => {})
    }
  }, [watching])

  // Whether per-row controls (e.g. a timer's remove button) can actually be
  // clicked right now, as opposed to merely being rendered. "interactive"
  // mode re-enables the whole body on hover, and an unlocked overlay is
  // always fully interactive, so rows are reachable in both cases. In
  // "clickthrough" mode only the header re-enables on hover — the body stays
  // click-through — and "display-only" never re-enables at all, so in either
  // of those (while locked, for clickthrough) row controls are dead weight
  // and callers should hide them rather than show a button that can't be
  // clicked. Positioning forces the whole window interactive, overriding all
  // of the above.
  const rowsInteractive = positioning || mode === 'interactive' || (mode === 'clickthrough' && !locked)

  return { locked, mode, toggleLocked, rootInteractionProps, headerInteractionProps, rowsInteractive }
}

// useOverlayPlacingSelf reports whether THIS overlay window is in "Move" mode.
// It reads the initial state on mount (so a freshly-opened window that the user
// asked to move picks it up even if it missed the broadcast) and subscribes to
// live changes from the main process.
function useOverlayPlacingSelf(): boolean {
  const [placing, setPlacing] = useState(false)
  useEffect(() => {
    let cancelled = false
    window.electron?.overlay?.amIPlacing?.()
      .then((v) => { if (!cancelled) setPlacing(!!v) })
      .catch(() => {})
    const off = window.electron?.overlay?.onPlacing?.((v) => {
      if (!cancelled) setPlacing(!!v)
    })
    return () => { cancelled = true; off?.() }
  }, [])
  return placing
}
