/**
 * ChatWindowPage — transparent always-on-top popout for one Chat Window
 * (route chat-window-window?id=<windowId>&name=<name>). Main opens one window
 * per chat window, keyed `chatWindow:<id>`.
 *
 * Lock mode and fade are one shared 'chatWindow' setting; opacity and font
 * size live on each window's definition, since each window has its own job
 * (a big raid-callout window, a small tells window). Ctrl+scroll changes the
 * font size and saves it to the window.
 *
 * Right-click a line for Copy, Copy /tell Name, Hide lines like this and
 * Keep lines like this; the last two open the editor in the main window
 * with the suggested rule.
 *
 * Item links (Zeal pipe chat) show the item in the Item Info overlay on
 * click, without taking focus, and copy its link code too when the window's
 * copy_link_on_click is on. A linked line's menu adds Show item / Copy item
 * link.
 *
 * In the tabs layout a tab row sits below the title bar (outside it, since
 * the title bar fades and is hidden in display-only mode); see useChatTabs.
 * With tabs_in_title the tabs take the title bar's row instead, browser
 * style, and stay up when the rest of the bar fades; where the bar is
 * hidden (display-only, a stack) they go back below it. With peek_on_tab,
 * a tab clicked on the collapsed window opens it for a look (useTabPeek).
 *
 * Locked click-through, only the title bar's buttons, the tabs, item links
 * and open menus take the mouse; the rest of the bar passes it to the game.
 * Right-click a tab to mute or unmute it, or to edit the tabs. Muting an
 * automatic tab first turns the automatic tabs into custom ones, so there
 * is something to save the mute on.
 */
import React, { useCallback, useEffect, useRef, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { MessagesSquare, Pencil } from 'lucide-react'
import ChatLinesView from '../components/overlays/ChatLinesView'
import ChatTabStrip from '../components/overlays/ChatTabStrip'
import { useChatWindows } from '../hooks/useChatWindows'
import { useChatTabs } from '../hooks/useChatTabs'
import { useNowMs } from '../hooks/useCustomOverlays'
import { CollapseToggle, useOverlayCollapse } from '../hooks/useOverlayCollapse'
import { useOverlayChromeFade } from '../hooks/useOverlayChromeFade'
import { useOverlayLock } from '../hooks/useOverlayLock'
import { useOverlayStack } from '../hooks/overlayStackContext'
import { DEFAULT_DIM_OPACITY, useDimOnHover } from '../hooks/useDimOnHover'
import { DEFAULT_PEEK_SECS, useTabPeek } from '../hooks/useTabPeek'
import { useWindowDrag } from '../hooks/useWindowDrag'
import OverlayLockButton from '../components/OverlayLockButton'
import { CHAT_WINDOW_COLOR, displayText, fontPx, replyName, scaleForPx } from '../lib/chatWindow'
import {
  MORE_TAB,
  hasCustomTabs,
  isConvTab,
  isCustomTab,
  materializeTabs,
  type ChatTab,
} from '../lib/chatTabs'
import { dismissChatPin, showItemDisplay } from '../services/api'
import { copyText } from '../lib/clipboard'
import { itemLinkCode } from '../lib/itemLink'
import type { ChatAppearance, ChatItemLink, ChatLine } from '../types/chatWindow'

const FONT_SAVE_MS = 500
// Pins expire server-side too; this tick only hides them on time.
const PIN_TICK_MS = 5000

interface LineMenu {
  line: ChatLine
  x: number
  y: number
  selection: string
}

// A line's item links for its menu: up to three, each name once, none when
// the window has item links off.
function menuLinks(l: ChatLine, linksOff?: boolean): ChatItemLink[] {
  if (linksOff) return []
  const seen = new Set<number>()
  return (l.links ?? []).filter((k) => !seen.has(k.item_id) && seen.add(k.item_id)).slice(0, 3)
}

// The line menu's row count, to keep it on screen.
function menuRows(l: ChatLine, linksOff?: boolean): number {
  return 3 + (replyName(l) ? 1 : 0) + 2 * menuLinks(l, linksOff).length
}

interface TabMenu {
  tab: ChatTab
  x: number
  y: number
}

export default function ChatWindowPage(): React.ReactElement {
  const [searchParams] = useSearchParams()
  const id = searchParams.get('id') ?? ''
  const urlName = searchParams.get('name') ?? ''

  const { locked, mode, toggleLocked, rootInteractionProps, headerInteractionProps, rowsInteractive } =
    useOverlayLock('chatWindow')
  const chromeFade = useOverlayChromeFade('chatWindow', mode === 'display-only')
  const { collapsed, toggleCollapsed, setCollapsed, headerRef } = useOverlayCollapse(mode !== 'display-only')
  const chrome = chromeFade || collapsed
  const onDragMouseDown = useWindowDrag()
  const inStack = !!useOverlayStack()

  // Appends go to this window's tabs for unread counts.
  const appendRef = useRef<(lines: ChatLine[], replay: boolean) => void>()
  const cw = useChatWindows((wid, lines, replay) => {
    if (wid === id) appendRef.current?.(lines, replay)
  })
  const win = cw.windows.find((w) => w.def.id === id)
  // In both pass-through modes rowsInteractive is true only while
  // positioning.
  const dimmed = useDimOnHover({
    enabled: !!win?.def.appearance.dim_on_hover,
    mode,
    locked,
    positioning: rowsInteractive,
  })
  const now = useNowMs((win?.state.pins.length ?? 0) > 0, cw.skewMs, PIN_TICK_MS)

  // Ctrl+scroll font size: shown at once, saved on a short debounce.
  const [fontOverride, setFontOverride] = useState<number | null>(null)
  const saveTimer = useRef<ReturnType<typeof setTimeout> | null>(null)
  const winRef = useRef(win)
  winRef.current = win
  const fontScale = fontOverride ?? win?.def.appearance.font_scale ?? 1
  const fontRef = useRef(fontScale)
  fontRef.current = fontScale

  const onWheel = useCallback((e: WheelEvent) => {
    if (!e.ctrlKey || e.deltaY === 0 || !winRef.current) return
    e.preventDefault()
    // 1 px per notch.
    const next = scaleForPx(fontPx(fontRef.current) + (e.deltaY < 0 ? 1 : -1))
    setFontOverride(next)
    if (saveTimer.current) clearTimeout(saveTimer.current)
    saveTimer.current = setTimeout(() => {
      saveTimer.current = null
      const w = winRef.current
      if (!w) return
      void cw.act(w.def.id, { action: 'appearance', appearance: { ...w.def.appearance, font_scale: next } })
    }, FONT_SAVE_MS)
  }, [cw])

  useEffect(() => {
    window.addEventListener('wheel', onWheel, { passive: false })
    return () => window.removeEventListener('wheel', onWheel)
  }, [onWheel])

  // Drop the local override once the saved value comes back.
  useEffect(() => {
    if (fontOverride !== null && !saveTimer.current && win?.def.appearance.font_scale === fontOverride) {
      setFontOverride(null)
    }
  }, [win?.def.appearance.font_scale, fontOverride])

  const [menu, setMenu] = useState<LineMenu | null>(null)
  const [tabMenu, setTabMenu] = useState<TabMenu | null>(null)
  useEffect(() => {
    if (!menu && !tabMenu) return
    const close = (): void => { setMenu(null); setTabMenu(null) }
    window.addEventListener('mousedown', close)
    window.addEventListener('blur', close)
    return () => {
      window.removeEventListener('mousedown', close)
      window.removeEventListener('blur', close)
    }
  }, [menu, tabMenu])

  const interactive = rowsInteractive || !locked

  // A short "Link copied" note after copying an item link.
  const [flash, setFlash] = useState('')
  useEffect(() => {
    if (!flash) return
    const t = window.setTimeout(() => setFlash(''), 1500)
    return () => window.clearTimeout(t)
  }, [flash])
  const showItem = (k: ChatItemLink): void => {
    void showItemDisplay(k.item_id).catch(() => {})
    void window.electron?.overlay?.showItemInfo?.().catch(() => {})
  }
  const copyItemLink = (k: ChatItemLink): void => {
    void copyText(itemLinkCode(k.item_id, k.name)).then((ok) => { if (ok) setFlash('Link copied') })
  }
  const onLinkClick = (k: ChatItemLink): void => {
    showItem(k)
    if (win?.def.appearance.copy_link_on_click) copyItemLink(k)
  }
  const opacity = win?.def.appearance.opacity ?? 0.85

  const openEditor = (extra = ''): void => {
    void window.electron?.app?.navigateMain?.(`/overlays?panel=chat:${encodeURIComponent(id)}${extra}`)
  }

  const menuItem = (label: string, run: () => void): React.ReactNode => (
    <button
      onMouseDown={(e) => e.stopPropagation()}
      onClick={() => { run(); setMenu(null); setTabMenu(null) }}
      style={{
        display: 'block',
        width: '100%',
        textAlign: 'left',
        padding: '4px 10px',
        border: 'none',
        background: 'transparent',
        color: 'rgba(255,255,255,0.85)',
        fontSize: 11,
        cursor: 'pointer',
        whiteSpace: 'nowrap',
      }}
      onMouseEnter={(e) => { e.currentTarget.style.backgroundColor = 'rgba(255,255,255,0.08)' }}
      onMouseLeave={(e) => { e.currentTarget.style.backgroundColor = 'transparent' }}
    >
      {label}
    </button>
  )

  const headerBtn: React.CSSProperties = {
    display: 'flex',
    alignItems: 'center',
    padding: '1px 5px',
    borderRadius: 3,
    border: '1px solid rgba(255,255,255,0.1)',
    backgroundColor: 'transparent',
    color: 'rgba(255,255,255,0.4)',
    cursor: 'pointer',
    lineHeight: 1,
    fontSize: 11,
  }

  const def = win ? { ...win.def, appearance: { ...win.def.appearance, font_scale: fontScale } } : null
  const tabs = useChatTabs({
    def: win?.def ?? null,
    lines: win?.state.lines ?? [],
    replay: !!win?.state.replay,
    persistKey: id || null,
  })
  appendRef.current = tabs.onAppend

  // Mute or unmute a tab: a conversation in this window's local state, any
  // other tab by saving the window (automatic tabs become custom first).
  const toggleMute = (t: ChatTab): void => {
    const quiet = !t.quiet
    if (isConvTab(t.id)) {
      tabs.setConvMuted(t.id, quiet)
      return
    }
    if (!win) return
    const a = win.def.appearance
    let next: ChatAppearance
    if (t.id === MORE_TAB) {
      next = { ...a, more_quiet: quiet || undefined }
    } else if (isCustomTab(t.id)) {
      const id = t.id.slice('t:'.length)
      next = { ...a, tabs: (a.tabs ?? []).map((d) => (d.id === id ? { ...d, quiet: quiet || undefined } : d)) }
    } else {
      if (hasCustomTabs(win.def)) return
      const key = t.id.slice('ch:'.length)
      const made = materializeTabs(win.def, win.state.lines)
      next = {
        ...a,
        tabs: made.map((d) => (d.sources.length === 1 && d.sources[0] === key ? { ...d, quiet: quiet || undefined } : d)),
      }
    }
    tabs.clearCount(t.id)
    void cw.act(win.def.id, { action: 'appearance', appearance: next })
  }
  const tabFontPx = Math.round(Math.max(10, Math.min(16, 11 * fontScale)))
  // In display-only mode rowsInteractive is true only while positioning,
  // which shows the title bar again.
  const headerHidden = inStack || (mode === 'display-only' && !rowsInteractive)
  const tabsInTitle = tabs.enabled && !!win?.def.appearance.tabs_in_title && !headerHidden
  // Faded chrome: the whole title bar, or all of it but the tabs.
  const fade: React.CSSProperties = {
    opacity: chrome ? 1 : 0,
    pointerEvents: chrome ? 'auto' : 'none',
    transition: 'opacity 0.4s ease',
  }
  const { peek } = useTabPeek({
    enabled: tabsInTitle && !!win?.def.appearance.peek_on_tab,
    secs: win?.def.appearance.peek_secs || DEFAULT_PEEK_SECS,
    collapsed,
    setCollapsed,
    lockWatching: locked && mode !== 'display-only',
  })
  const tabStrip = (inTitle: boolean): React.ReactNode => (
    <ChatTabStrip
      tabs={tabs.tabs}
      active={tabs.active}
      unread={tabs.unread}
      onSelect={(tid) => { tabs.select(tid); if (inTitle) peek() }}
      onClose={tabs.close}
      onCloseAllRead={tabs.closeAllRead}
      onTabMenu={(tab, x, y) => { setMenu(null); setTabMenu({ tab, x, y }) }}
      fontPx={tabFontPx}
      interactive={mode !== 'display-only' || !locked}
      interactionProps={headerInteractionProps}
      inTitle={inTitle}
    />
  )
  const pinCount = win?.state.pins.filter((p) => p.until > now).length ?? 0

  return (
    <div
      {...rootInteractionProps}
      style={{
        width: '100%',
        height: '100%',
        backgroundColor: `rgba(10,10,12,${chrome ? opacity : 0})`,
        border: `1px solid rgba(255,255,255,${chrome ? 0.12 : 0})`,
        opacity: dimmed ? win?.def.appearance.dim_opacity || DEFAULT_DIM_OPACITY : 1,
        transition: 'background-color 0.4s ease, border-color 0.4s ease, opacity 0.15s ease',
        borderRadius: 8,
        display: 'flex',
        flexDirection: 'column',
        overflow: 'hidden',
        fontFamily: 'system-ui, -apple-system, sans-serif',
        color: 'rgba(255,255,255,0.9)',
      }}
    >
      <div
        ref={headerRef}
        onMouseDown={onDragMouseDown}
        className={`overlay-header ${locked ? 'no-drag' : 'drag-region'}`}
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          gap: 6,
          padding: tabsInTitle ? '2px 8px 2px 3px' : '5px 8px',
          borderBottom: `1px solid rgba(255,255,255,${chrome || !tabsInTitle ? 0.1 : 0})`,
          backgroundColor: `rgba(255,255,255,${chrome || !tabsInTitle ? 0.04 : 0})`,
          flexShrink: 0,
          userSelect: 'none',
          ...(tabsInTitle
            ? { transition: 'background-color 0.4s ease, border-color 0.4s ease' }
            : fade),
        }}
      >
        {tabsInTitle ? (
          tabStrip(true)
        ) : (
          <div style={{ display: 'flex', alignItems: 'center', gap: 5, minWidth: 0 }}>
            <MessagesSquare size={11} style={{ color: CHAT_WINDOW_COLOR, flexShrink: 0 }} />
            <span
              style={{
                fontSize: 11,
                fontWeight: 700,
                color: 'rgba(255,255,255,0.8)',
                overflow: 'hidden',
                textOverflow: 'ellipsis',
                whiteSpace: 'nowrap',
              }}
            >
              {win?.def.name || urlName || 'Chat window'}
            </span>
            {win && !win.def.enabled && (
              <span style={{ fontSize: 9, color: 'rgba(255,255,255,0.4)' }}>paused</span>
            )}
          </div>
        )}
        <div
          {...headerInteractionProps}
          className="no-drag"
          style={{
            display: 'flex',
            alignItems: 'center',
            gap: 6,
            flexShrink: 0,
            ...(tabsInTitle ? fade : {}),
          }}
        >
          {tabsInTitle && win && !win.def.enabled && (
            <span style={{ fontSize: 9, color: 'rgba(255,255,255,0.4)' }}>paused</span>
          )}
          <CollapseToggle
            collapsed={collapsed}
            onToggle={toggleCollapsed}
            summary={collapsed && pinCount ? `${pinCount} pinned` : null}
          />
          {win && (
            <button onClick={() => openEditor()} style={headerBtn} title="Edit this chat window">
              <Pencil size={10} />
            </button>
          )}
          <OverlayLockButton locked={locked} onToggle={toggleLocked} />
          <button
            onClick={() => window.electron?.overlay?.closeChatWindow(id)}
            style={headerBtn}
            title="Close window"
          >
            ×
          </button>
        </div>
      </div>

      {!collapsed && (win && def ? (
        <ChatLinesView
          def={def}
          lines={tabs.lines}
          pins={win.state.pins}
          nowMs={now}
          interactive={interactive}
          linksInteractive={mode !== 'display-only' || !locked}
          linkProps={headerInteractionProps}
          viewKey={tabs.active}
          between={tabs.enabled && !tabsInTitle && tabStrip(false)}
          onDismissPin={(seq) => void dismissChatPin(win.def.id, seq).catch(() => {})}
          onLinkClick={onLinkClick}
          onLineMenu={(line, x, y) =>
            setMenu({ line, x, y, selection: window.getSelection()?.toString() ?? '' })
          }
          emptyText={chrome ? 'Nothing yet. Matching lines show up here.' : undefined}
        />
      ) : (
        cw.loaded && chrome && (
          <div style={{ padding: '14px 10px', fontSize: 11, color: 'rgba(255,255,255,0.4)', textAlign: 'center' }}>
            This chat window no longer exists.
          </div>
        )
      ))}

      {menu && (
        <div
          {...headerInteractionProps}
          onMouseDown={(e) => e.stopPropagation()}
          style={{
            position: 'fixed',
            left: Math.min(menu.x, window.innerWidth - 170),
            top: Math.min(menu.y, window.innerHeight - 8 - 22 * menuRows(menu.line, win?.def.appearance.no_item_links)),
            zIndex: 10,
            minWidth: 160,
            padding: '3px 0',
            borderRadius: 4,
            border: '1px solid rgba(255,255,255,0.15)',
            backgroundColor: 'rgba(24,24,28,0.97)',
            boxShadow: '0 4px 12px rgba(0,0,0,0.5)',
          }}
        >
          {menuItem(menu.selection ? 'Copy selection' : 'Copy line', () => {
            void copyText(menu.selection || (win ? displayText(win.def, menu.line) : menu.line.text))
          })}
          {replyName(menu.line) &&
            menuItem(`Copy /tell ${replyName(menu.line)}`, () => {
              // The game can't be typed into from outside, so this goes on
              // the clipboard to paste into the chat box.
              void copyText(`/tell ${replyName(menu.line)} `)
            })}
          {menuLinks(menu.line, win?.def.appearance.no_item_links).map((k) => (
            <React.Fragment key={`${k.item_id}@${k.start}`}>
              {menuItem(`Show ${k.name}`, () => showItem(k))}
              {menuItem(`Copy ${k.name} link`, () => copyItemLink(k))}
            </React.Fragment>
          ))}
          {menuItem('Hide lines like this…', () => openEditor(`&suggest=${menu.line.seq}&mode=hide`))}
          {menuItem('Keep lines like this…', () => openEditor(`&suggest=${menu.line.seq}&mode=keep`))}
        </div>
      )}

      {flash && (
        <div
          style={{
            position: 'fixed',
            left: '50%',
            bottom: 8,
            transform: 'translateX(-50%)',
            zIndex: 20,
            padding: '2px 8px',
            borderRadius: 4,
            fontSize: 11,
            color: '#fff',
            backgroundColor: 'rgba(34,197,94,0.85)',
            pointerEvents: 'none',
          }}
        >
          {flash}
        </div>
      )}

      {tabMenu && (
        <div
          {...headerInteractionProps}
          onMouseDown={(e) => e.stopPropagation()}
          style={{
            position: 'fixed',
            left: Math.min(tabMenu.x, window.innerWidth - 170),
            top: Math.min(tabMenu.y, window.innerHeight - 70),
            zIndex: 30,
            minWidth: 160,
            padding: '3px 0',
            borderRadius: 4,
            border: '1px solid rgba(255,255,255,0.15)',
            backgroundColor: 'rgba(24,24,28,0.97)',
            boxShadow: '0 4px 12px rgba(0,0,0,0.5)',
          }}
        >
          {menuItem(tabMenu.tab.quiet ? 'Unmute notifications' : 'Mute notifications', () => toggleMute(tabMenu.tab))}
          {menuItem('Edit tabs…', () => openEditor('&section=tabs'))}
        </div>
      )}
    </div>
  )
}
