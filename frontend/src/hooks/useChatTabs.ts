/**
 * useChatTabs — the tabs layout of one chat window: its tabs, the active
 * one, unread counts and tell conversations. The tab lists and the unread
 * rules are pure helpers in lib/chatTabs; this hook holds the state.
 *
 * Unread counts only come from live appends (onAppend, fed by
 * useChatWindows), never from snapshots, so a history merge, refetch or
 * replay swap can't make anything look new.
 *
 * Tell conversations (with their mute) and the active tab persist per
 * window in localStorage. While a Log Feed replay runs they live in memory
 * only, starting blank, and the saved ones come back when it ends; counts
 * are cleared whenever replay starts or stops.
 *
 * persistKey null (the editor preview) keeps everything in memory.
 */
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import type { ChatLine, ChatWindowDef } from '../types/chatWindow'
import {
  DEFAULT_MAX_TELL_TABS,
  afterConvClose,
  applyAppend,
  baseTabs,
  closeConv,
  convTabId,
  convTabs,
  discoverConvs,
  enforceCap,
  isConvTab,
  lineInTab,
  muteTab,
  openConv,
  resolveActive,
  selectTab,
  setConvQuiet,
  shownUnread,
  tabLineCounts,
  tellTabsOn,
  type ChatTab,
  type Convs,
  type Counts,
} from '../lib/chatTabs'

interface Saved {
  active?: string
  convs?: Convs
}

function storageKey(id: string): string {
  return `pq.chatTabs.${id}`
}

function load(key: string | null): Saved {
  if (!key) return {}
  try {
    const raw = localStorage.getItem(storageKey(key))
    return raw ? (JSON.parse(raw) as Saved) : {}
  } catch {
    return {}
  }
}

export interface ChatTabsState {
  enabled: boolean
  tabs: ChatTab[]
  active: string
  select: (id: string) => void
  close: (id: string) => void
  closeAllRead: () => void
  unread: (id: string) => number
  // Mute or unmute a conversation tab (custom and More tabs are muted by
  // saving the window; see ChatWindowPage). Zeroes its count either way.
  setConvMuted: (id: string, quiet: boolean) => void
  // Zero a tab's count (after muting it).
  clearCount: (id: string) => void
  // The active tab's lines (all lines when tabs are off).
  lines: ChatLine[]
  onAppend: (lines: ChatLine[], replay: boolean) => void
}

export function useChatTabs({
  def,
  lines,
  replay,
  persistKey,
}: {
  def: ChatWindowDef | null
  lines: ChatLine[]
  replay: boolean
  persistKey: string | null
}): ChatTabsState {
  const enabled = def?.appearance.layout === 'tabs'
  const tellTabs = !!def && tellTabsOn(def)
  const cap = def?.appearance.max_tell_tabs || DEFAULT_MAX_TELL_TABS

  const [saved] = useState(() => (replay ? {} : load(persistKey)))
  const [convs, setConvs] = useState<Convs>(() => (replay ? {} : saved.convs ?? {}))
  const [activeRaw, setActive] = useState<string>(saved.active ?? '')
  const [counts, setCounts] = useState<Counts>({})

  // Replay start/stop: clear counts; swap to blank or saved conversations.
  const replayRef = useRef(replay)
  useEffect(() => {
    if (replayRef.current === replay) return
    replayRef.current = replay
    setCounts({})
    setConvs(replay ? {} : load(persistKey).convs ?? {})
  }, [replay, persistKey])

  const tabs = useMemo<ChatTab[]>(() => {
    if (!def || !enabled) return []
    return [...baseTabs(def, lines), ...(tellTabs ? convTabs(def, convs) : [])]
  }, [def, enabled, tellTabs, lines, convs])

  const active = resolveActive(activeRaw, tabs)
  const lineCounts = useMemo(() => (enabled ? tabLineCounts(tabs, lines) : {}), [enabled, tabs, lines])

  const unread = useCallback(
    (id: string): number => shownUnread(id, counts, { tabs, tellTabs }, lineCounts),
    [counts, tabs, tellTabs, lineCounts],
  )

  // Snapshot discovery of tell conversations.
  useEffect(() => {
    if (!tellTabs) return
    setConvs((c) => discoverConvs(c, lines))
  }, [lines, tellTabs])

  // Keep open conversations within the cap (after opens, reads, loads and
  // cap changes).
  useEffect(() => {
    if (!tellTabs) return
    const keep = isConvTab(active) ? active.slice('tell:'.length) : null
    setConvs((c) => enforceCap(c, cap, (p) => unread(convTabId(p)), keep, lines))
  }, [convs, cap, unread, tellTabs, active, lines])

  // Persist (never during replay or in the preview).
  useEffect(() => {
    if (!persistKey || replay) return
    try {
      localStorage.setItem(storageKey(persistKey), JSON.stringify({ active: activeRaw, convs }))
    } catch {
      // storage full or unavailable: tabs still work for this session
    }
  }, [persistKey, replay, activeRaw, convs])

  // The latest values for callbacks that must stay stable (onAppend is
  // registered once by the page).
  const live = useRef({ enabled, tellTabs, tabs, active, convs, lines })
  live.current = { enabled, tellTabs, tabs, active, convs, lines }

  const select = useCallback((id: string) => {
    setActive(id)
    const { tabs: t, tellTabs: tt } = live.current
    setCounts((c) => selectTab(c, id, { tabs: t, tellTabs: tt }))
  }, [])

  const close = useCallback((id: string) => {
    if (!isConvTab(id)) return
    const peer = id.slice('tell:'.length)
    setConvs((c) => closeConv(c, peer, live.current.lines))
    setCounts((c) => {
      const next = { ...c }
      delete next[id]
      return next
    })
    if (live.current.active === id) {
      setActive(afterConvClose(live.current.tabs.filter((t) => t.id !== id)))
    }
  }, [])

  const closeAllRead = useCallback(() => {
    setConvs((c) => {
      let out = c
      for (const [peer, rec] of Object.entries(c)) {
        const id = convTabId(peer)
        if (rec.open && id !== live.current.active && unread(id) === 0) out = closeConv(out, peer, live.current.lines)
      }
      return out
    })
  }, [unread])

  const clearCount = useCallback((id: string) => setCounts((c) => muteTab(c, id)), [])

  const setConvMuted = useCallback((id: string, quiet: boolean) => {
    if (!isConvTab(id)) return
    setConvs((c) => setConvQuiet(c, id.slice('tell:'.length), quiet))
    setCounts((c) => muteTab(c, id))
  }, [])

  const onAppend = useCallback((appended: ChatLine[], isReplay: boolean) => {
    const { enabled: on, tellTabs: tt, tabs: t, active: cur, convs: cv } = live.current
    if (!on) return
    if (tt) {
      for (const l of appended) {
        if (l.channel === 'tell') setConvs((c) => openConv(c, l))
      }
    }
    if (isReplay) return
    setCounts((c) =>
      applyAppend(c, appended, { tabs: t, active: cur, tellTabs: tt, convQuiet: (p) => !!cv[p]?.quiet }),
    )
  }, [])

  const shown = useMemo(() => {
    const tab = tabs.find((t) => t.id === active)
    return enabled && tab ? lines.filter((l) => lineInTab(tab, l, tabs)) : lines
  }, [enabled, active, tabs, lines])

  return {
    enabled,
    tabs,
    active,
    select,
    close,
    closeAllRead,
    unread,
    setConvMuted,
    clearCount,
    lines: shown,
    onAppend,
  }
}
