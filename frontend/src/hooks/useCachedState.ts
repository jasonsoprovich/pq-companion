import { useCallback, useReducer, useRef, useState } from 'react'
import { useLocation } from 'react-router-dom'

// Module-level cache of per-page UI state (search queries, filters, scroll).
// It survives a component unmount/remount within the session, so navigating
// from a search list into a detail view and pressing Back restores the search
// instead of resetting to an empty page (issue #9). It intentionally resets on
// app restart — this is a desktop app, so URL-bookmarkable search state isn't
// needed, and keeping it out of the URL avoids per-filter serialization.
const cache = new Map<string, unknown>()

// useCachedState is a drop-in replacement for useState whose value persists
// under `key` across mounts. Pass a stable, page-unique key, e.g. "zones.query".
export function useCachedState<T>(
  key: string,
  initial: T,
): [T, (value: T | ((prev: T) => T)) => void] {
  const [state, setState] = useState<T>(() => (cache.has(key) ? (cache.get(key) as T) : initial))

  const set = useCallback(
    (value: T | ((prev: T) => T)) => {
      setState((prev) => {
        const next = typeof value === 'function' ? (value as (p: T) => T)(prev) : value
        cache.set(key, next)
        return next
      })
    },
    [key],
  )

  return [state, set]
}

// clearCachedState drops a single cached key (e.g. when a reset button should
// forget the saved value too).
export function clearCachedState(key: string): void {
  cache.delete(key)
}

// ── Per-history-entry state ──────────────────────────────────────────────────

// Values keyed by the router location key + a caller key. Each history entry
// gets its own key, so state set while viewing a page (the open detail tab,
// which recipe rows are expanded, …) comes back when Back/Forward returns to
// that exact entry, while a fresh navigation to the same page starts from the
// default — the same way a browser restores a page from its back/forward cache.
const entryCache = new Map<string, unknown>()
const ENTRY_CACHE_MAX = 5000

// useEntryState is a useState that is scoped to the current history entry.
// `key` must be unique within the page (e.g. `item-tab:${id}`).
export function useEntryState<T>(
  key: string,
  initial: T,
): [T, (value: T | ((prev: T) => T)) => void] {
  const location = useLocation()
  const fullKey = `${location.key}|${key}`
  const [, rerender] = useReducer((n: number) => n + 1, 0)

  const value = entryCache.has(fullKey) ? (entryCache.get(fullKey) as T) : initial

  // `initial` is read through a ref so callers can pass a freshly computed
  // default each render without changing the setter's identity.
  const initialRef = useRef(initial)
  initialRef.current = initial

  const set = useCallback(
    (v: T | ((prev: T) => T)) => {
      const prev = entryCache.has(fullKey) ? (entryCache.get(fullKey) as T) : initialRef.current
      const next = typeof v === 'function' ? (v as (p: T) => T)(prev) : v
      entryCache.delete(fullKey) // re-insert so Map order tracks recency
      entryCache.set(fullKey, next)
      if (entryCache.size > ENTRY_CACHE_MAX) {
        const oldest = entryCache.keys().next().value
        if (oldest !== undefined) entryCache.delete(oldest)
      }
      rerender()
    },
    [fullKey],
  )

  return [value, set]
}
