import { useCallback, useEffect, useRef, useState } from 'react'
import { OVERLAY_CURSOR_EVENT } from './useOverlayLock'

type Point = { x: number; y: number } | null

// How long a peeked window stays open with the cursor off it, unless the
// window sets its own (appearance.peek_secs; mirrors chatwindow's).
export const DEFAULT_PEEK_SECS = 4
export const MIN_PEEK_SECS = 1
export const MAX_PEEK_SECS = 30

/**
 * Peek on tab: clicking a tab of a collapsed chat window opens it to show
 * that tab, and folds it back once the cursor has been off the window for
 * `secs`. Only a peek folds back: a window you expanded with its chevron
 * stays open, and collapsing it yourself ends the peek.
 *
 * The cursor comes from the main process, since mouseleave is unreliable in
 * an overlay (see useOverlayChromeFade). Locked (click-through or
 * interactive), useOverlayLock already watches it and relays each report
 * (OVERLAY_CURSOR_EVENT); unlocked, this watches it for the peek's length.
 * The two never overlap, which matters: the main process's watch is one
 * flag per window, not counted.
 *
 * Returns `peek`, to call when a tab is picked.
 */
export function useTabPeek({
  enabled,
  secs,
  collapsed,
  setCollapsed,
  lockWatching,
}: {
  enabled: boolean
  secs: number
  collapsed: boolean
  setCollapsed: (collapse: boolean) => void
  // useOverlayLock is watching the cursor (locked, not display-only).
  lockWatching: boolean
}): { peek: () => void } {
  const [peeking, setPeeking] = useState(false)
  const [inside, setInside] = useState(true)
  // The expand we asked for hasn't landed yet.
  const openingRef = useRef(false)

  const peek = useCallback(() => {
    if (!enabled || !collapsed) return
    openingRef.current = true
    setInside(true)
    setPeeking(true)
    setCollapsed(false)
  }, [enabled, collapsed, setCollapsed])

  // A collapse (ours or yours) ends the peek; the option going off too.
  useEffect(() => {
    if (!collapsed) {
      openingRef.current = false
      return
    }
    if (!openingRef.current) setPeeking(false)
  }, [collapsed])
  useEffect(() => {
    if (!enabled) setPeeking(false)
  }, [enabled])

  const watching = peeking && !collapsed
  useEffect(() => {
    if (!watching) return
    const onPoint = (pt: Point): void => setInside(pt !== null)
    if (lockWatching) {
      const on = (e: Event): void => onPoint((e as CustomEvent<Point>).detail)
      window.addEventListener(OVERLAY_CURSOR_EVENT, on)
      return () => window.removeEventListener(OVERLAY_CURSOR_EVENT, on)
    }
    const api = window.electron?.overlay
    if (!api?.watchCursor || !api.onCursor) return
    const off = api.onCursor(onPoint)
    api.watchCursor(true).catch(() => {})
    return () => {
      off()
      api.watchCursor?.(false).catch(() => {})
    }
  }, [watching, lockWatching])

  useEffect(() => {
    if (!watching || inside) return
    const t = window.setTimeout(() => {
      setPeeking(false)
      setCollapsed(true)
    }, secs * 1000)
    return () => window.clearTimeout(t)
  }, [watching, inside, secs, setCollapsed])

  return { peek }
}
