import { useCallback, useEffect, useRef, useState } from 'react'
import { getConfig } from '../services/api'
import { useOverlayPositionMode } from './useOverlayPositionMode'
import { resolveFadeEnabled } from '../lib/overlays'
import type { OverlayName } from '../lib/overlays'
import { useOverlayStack } from './overlayStackContext'
import { OVERLAY_CURSOR_EVENT } from './useOverlayLock'

const POLL_INTERVAL = 3000

// Delay between the cursor leaving the overlay and the chrome fading out,
// used when preferences.overlay_fade_delay_secs is unset (0/missing).
const DEFAULT_FADE_DELAY_MS = 2500

// The longest the chrome stays up past the delay while the cursor rests on a
// title-bar control, in case a dropped mouseleave leaves us thinking it
// still does.
const CONTROL_HOLD_MS = 30000

// Controls the fade must not pull out from under a still cursor.
const CONTROL_SELECTOR = 'button, a, input, select, textarea'

function isControl(el: Element | null): boolean {
  return !!el?.closest(CONTROL_SELECTOR)
}

/**
 * Drives the optional "fade when inactive" overlay behaviour
 * (preferences.overlay_fade_enabled): a few seconds after the cursor leaves
 * the overlay window the chrome — root background, border, title bar — fades
 * to fully transparent, leaving only content (timer bars, NPC stats) visible.
 * Re-entering the window restores the chrome instantly.
 *
 * Returns whether the chrome should currently be shown. Pages render the
 * chrome at the configured overlay opacity when true and fully transparent
 * when false, with a CSS transition between the two. Always returns true
 * while the preference is off.
 *
 * Activity is tracked by mouse *movement* over the window rather than paired
 * mouseenter/mouseleave. The overlay fills its frameless window, so any move
 * within the page is a move over the overlay; each move shows the chrome and
 * restarts a fade countdown, and the chrome fades once movement stops for the
 * delay. While locked the window is click-through and gets no mouse events,
 * so the cursor reports useOverlayLock relays from the main process
 * (OVERLAY_CURSOR_EVENT) count as movement too.
 *
 * Why movement and not mouseenter/mouseleave: in an Electron overlay the
 * leave event is frequently dropped. Toggling passthrough
 * (setIgnoreMouseEvents) under a moving cursor confuses Chromium's boundary
 * tracking, so after a few rapid hovers a mouseleave never arrives, the old
 * `hovered` flag stuck true, and the chrome stayed visible forever (never
 * responding to hover again). Absence of movement can't be "dropped", so the
 * countdown always eventually fires and the fade self-heals.
 *
 * Except over a control: a cursor resting on a title-bar button (aiming at
 * the small Clear button, say) is still using the overlay. Fading there set
 * the header to pointer-events: none under a cursor that still showed the
 * hand, so the click went nowhere. While the cursor sits on a control the
 * countdown restarts instead, up to CONTROL_HOLD_MS.
 *
 * `name` picks up the overlay's own override from
 * preferences.overlay_fade_modes ("on" / "off"), falling back to the global
 * toggle when unset — see resolveFadeEnabled.
 *
 * `displayOnly` is true when the caller's overlay_locked_modes is set to
 * "display-only" (see useOverlayLock): that mode promises a pure HUD that
 * never reacts to the mouse at all, so the forwarded move events driving the
 * fade above must not reveal the chrome either — otherwise hovering a
 * display-only overlay still flashes its background/border/title bar in,
 * which is exactly the capture-looking behaviour display-only exists to
 * prevent. positionMode still wins over displayOnly so a display-only HUD
 * stays visible and grabbable while the user is repositioning it.
 */
export function useOverlayChromeFade(name: OverlayName, displayOnly = false): boolean {
  // Inside a stack, the stack's fade.
  const stack = useOverlayStack()
  if (stack) return stack.chrome
  return useWindowChromeFade(name, displayOnly)
}

function useWindowChromeFade(name: OverlayName, displayOnly: boolean): boolean {
  const [enabled, setEnabled] = useState(false)
  const [delayMs, setDelayMs] = useState(DEFAULT_FADE_DELAY_MS)
  const [chromeVisible, setChromeVisible] = useState(true)
  const fadeTimer = useRef<number | null>(null)
  // Whether the cursor was last seen over a control, and since when the
  // fade has been held off for it.
  const overControl = useRef(false)
  const holdSince = useRef<number | null>(null)
  // Read inside the movement handler (a stable listener) so live config
  // changes take effect without re-subscribing.
  const enabledRef = useRef(enabled)
  enabledRef.current = enabled
  const delayRef = useRef(delayMs)
  delayRef.current = delayMs
  // Read inside the movement handler like enabledRef — a display-only overlay
  // must ignore the forwarded move events entirely, not just hide the result.
  const displayOnlyRef = useRef(displayOnly)
  displayOnlyRef.current = displayOnly
  // While positioning overlays the chrome must stay visible so a faded-out or
  // empty overlay is still visible and grabbable.
  const positionMode = useOverlayPositionMode()

  const clearFade = useCallback(() => {
    if (fadeTimer.current !== null) {
      window.clearTimeout(fadeTimer.current)
      fadeTimer.current = null
    }
  }, [])

  const scheduleFade = useCallback(() => {
    clearFade()
    const fire = (): void => {
      fadeTimer.current = null
      if (overControl.current) {
        const now = Date.now()
        holdSince.current ??= now
        if (now - holdSince.current < CONTROL_HOLD_MS) {
          fadeTimer.current = window.setTimeout(fire, delayRef.current)
          return
        }
      }
      holdSince.current = null
      setChromeVisible(false)
    }
    fadeTimer.current = window.setTimeout(fire, delayRef.current)
  }, [clearFade])

  // Poll the config so a settings change is picked up live, mirroring
  // useOverlayOpacity.
  useEffect(() => {
    let cancelled = false
    const fetch = (): void => {
      getConfig()
        .then((c) => {
          if (cancelled) return
          setEnabled(
            resolveFadeEnabled(
              c.preferences.overlay_fade_modes,
              name,
              Boolean(c.preferences.overlay_fade_enabled),
            ),
          )
          const secs = c.preferences.overlay_fade_delay_secs
          setDelayMs(secs && secs > 0 ? secs * 1000 : DEFAULT_FADE_DELAY_MS)
        })
        .catch(() => {})
    }
    fetch()
    const id = setInterval(fetch, POLL_INTERVAL)
    return () => { cancelled = true; clearInterval(id) }
  }, [name])

  useEffect(() => {
    // Any movement over the overlay = active: show chrome, restart countdown.
    const onMove = (e: Event): void => {
      if (!enabledRef.current || displayOnlyRef.current) return
      if (e instanceof MouseEvent) {
        overControl.current = isControl(e.target as Element | null)
      } else {
        const pt = (e as CustomEvent<{ x: number; y: number } | null>).detail
        if (!pt) {
          // The cursor left a locked window.
          overControl.current = false
          scheduleFade()
          return
        }
        overControl.current = isControl(document.elementFromPoint(pt.x, pt.y))
      }
      if (!overControl.current) holdSince.current = null
      setChromeVisible(true)
      scheduleFade()
    }
    // A leave, when it does arrive, is a fast path to start the countdown; the
    // movement handler is the reliable backstop when it doesn't.
    const onLeave = (): void => {
      overControl.current = false
      if (!enabledRef.current || displayOnlyRef.current) return
      scheduleFade()
    }
    window.addEventListener('mousemove', onMove)
    window.addEventListener(OVERLAY_CURSOR_EVENT, onMove)
    document.documentElement.addEventListener('mouseleave', onLeave)
    return () => {
      window.removeEventListener('mousemove', onMove)
      window.removeEventListener(OVERLAY_CURSOR_EVENT, onMove)
      document.documentElement.removeEventListener('mouseleave', onLeave)
      clearFade()
    }
  }, [scheduleFade, clearFade])

  // React to the preference toggling: off → chrome pinned on; on → reveal the
  // chrome and start the countdown so an untouched overlay fades shortly after
  // it opens (matching the prior behaviour), without needing a first hover.
  useEffect(() => {
    if (!enabled) {
      clearFade()
      setChromeVisible(true)
    } else {
      setChromeVisible(true)
      scheduleFade()
    }
  }, [enabled, delayMs, scheduleFade, clearFade])

  return positionMode || (!displayOnly && chromeVisible)
}
