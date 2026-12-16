import { useEffect, useState } from 'react'
import { OVERLAY_CURSOR_EVENT } from './useOverlayLock'

type Point = { x: number; y: number } | null

// How visible a dimmed window stays unless the window sets its own level
// (appearance.dim_opacity; mirrors chatwindow.DefaultDimOpacity).
export const DEFAULT_DIM_OPACITY = 0.15
export const MIN_DIM_OPACITY = 0.05
export const MAX_DIM_OPACITY = 0.9

/**
 * Dims a click-through overlay while the cursor is over it, so what the game
 * draws underneath (EQ's own right-click menus, the spell bar) shows
 * through. Returns whether to dim right now.
 *
 * - "clickthrough" mode, locked: the cursor reports useOverlayLock relays
 *   (OVERLAY_CURSOR_EVENT). Hot regions (header, tabs, item links) take the
 *   mouse, so the window stays solid over them.
 * - "display-only" mode: the lock hook doesn't watch the cursor there, so
 *   this asks the main process for reports itself. Nothing is hot.
 *
 * Off in every other state: an interactive window is being used, and while
 * positioning the window must stay visible.
 */
export function useDimOnHover({
  enabled,
  mode,
  locked,
  positioning,
}: {
  enabled: boolean
  mode: string
  locked: boolean
  positioning: boolean
}): boolean {
  const [dim, setDim] = useState(false)
  const clickthrough = enabled && !positioning && locked && mode === 'clickthrough'
  const displayOnly = enabled && !positioning && mode === 'display-only'

  useEffect(() => {
    if (!clickthrough && !displayOnly) {
      setDim(false)
      return
    }
    const onPoint = (pt: Point, hotCounts: boolean): void => {
      if (!pt) {
        setDim(false)
        return
      }
      const el = document.elementFromPoint(pt.x, pt.y)
      setDim(!!el && !(hotCounts && el.closest('[data-overlay-hot]')))
    }
    if (clickthrough) {
      const on = (e: Event): void => onPoint((e as CustomEvent<Point>).detail, true)
      window.addEventListener(OVERLAY_CURSOR_EVENT, on)
      return () => {
        window.removeEventListener(OVERLAY_CURSOR_EVENT, on)
        setDim(false)
      }
    }
    const api = window.electron?.overlay
    if (!api?.watchCursor || !api.onCursor) return
    const off = api.onCursor((pt) => onPoint(pt, false))
    api.watchCursor(true).catch(() => {})
    return () => {
      off()
      api.watchCursor?.(false).catch(() => {})
      setDim(false)
    }
  }, [clickthrough, displayOnly])

  return dim
}
