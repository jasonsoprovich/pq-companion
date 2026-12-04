/**
 * ItemInfoWindowPage — transparent always-on-top overlay showing the summary
 * card (ItemInfoCard) for the item last opened in game, fed by the proposed
 * Zeal item pipe message. Links inside open in the main window rather than
 * navigating this one.
 *
 * With no item (before the first, or after Clear) it folds to its title bar,
 * and opens back up for the next item. With an auto-clear delay set, the item
 * clears itself once that long passes without a new item or the mouse over
 * the window, so the overlay only takes space while it's useful.
 */
import React, { useCallback, useEffect, useRef } from 'react'
import { Info, Trash2 } from 'lucide-react'
import ItemInfoView from '../components/overlays/ItemInfoView'
import CopyItemLinkButton from '../components/overlays/CopyItemLinkButton'
import { useItemDisplay } from '../hooks/useItemDisplay'
import { useItemInfoSettings } from '../hooks/useItemInfoSettings'
import { AppNavigateContext } from '../hooks/useAppNavigate'
import { openRouteInMain } from '../lib/overlayNav'
import { useOverlayOpacity } from '../hooks/useOverlayOpacity'
import { CollapseToggle, useOverlayCollapse } from '../hooks/useOverlayCollapse'
import { useOverlayChromeFade } from '../hooks/useOverlayChromeFade'
import { useOverlayLock } from '../hooks/useOverlayLock'
import { useWindowDrag } from '../hooks/useWindowDrag'
import OverlayLockButton from '../components/OverlayLockButton'
import { ActiveCharacterProvider, useActiveCharacter } from '../contexts/ActiveCharacterContext'
import { useWebSocket, type WsMessage } from '../hooks/useWebSocket'
import { WSEvent } from '../lib/wsEvents'
import { clearItemDisplay, listCharacters } from '../services/api'

// Overlay windows render outside the main Layout, so nothing fills the
// active-character context here. The card's wishlist star needs it, so this
// mirrors CharacterSwitcher's sync: initial fetch, 30s poll, live detection.
function ActiveCharacterSync(): null {
  const { setActive } = useActiveCharacter()
  useEffect(() => {
    const refresh = () => {
      listCharacters()
        .then((d) => setActive(d.active, d.manual))
        .catch(() => undefined)
    }
    refresh()
    const id = setInterval(refresh, 30_000)
    return () => clearInterval(id)
  }, [setActive])
  const handle = useCallback(
    (msg: WsMessage) => {
      if (msg.type !== WSEvent.ConfigCharacterDetected) return
      const name = (msg.data as { character?: string } | null)?.character ?? ''
      if (name) setActive(name, false)
    },
    [setActive],
  )
  useWebSocket(handle)
  return null
}

export default function ItemInfoWindowPage(): React.ReactElement {
  const opacity = useOverlayOpacity('itemInfo')
  const { locked, mode, toggleLocked, rootInteractionProps, headerInteractionProps } =
    useOverlayLock('itemInfo')
  const chromeFade = useOverlayChromeFade('itemInfo', mode === 'display-only')
  // Collapse to title bar. A collapsed window is only its title bar, so keep
  // that visible through the inactive fade.
  const { collapsed, toggleCollapsed, setCollapsed, headerRef } = useOverlayCollapse(mode !== 'display-only')
  const chrome = chromeFade || collapsed
  const onDragMouseDown = useWindowDrag()
  const display = useItemDisplay()
  const { raw } = useItemInfoSettings('popout')
  const hideSecs = raw?.auto_hide_secs ?? 0
  const hovered = useRef(false)
  const hideTimer = useRef<number | null>(null)
  const hasItem = display.shown !== null

  const collapsedSummary = display.item ? display.item.name : hasItem ? display.shown?.name ?? null : 'no item'

  // Fold to the title bar while there's nothing to show; open back up for
  // each new item, even if it was folded by hand.
  useEffect(() => {
    if (!display.loaded || mode === 'display-only') return
    setCollapsed(!hasItem)
  }, [display.loaded, display.shown, hasItem, mode, setCollapsed])

  // (Re)arms the auto-clear countdown; a hovered window re-arms on leave.
  const armHide = React.useCallback(() => {
    if (hideTimer.current) window.clearTimeout(hideTimer.current)
    hideTimer.current = null
    if (hideSecs <= 0 || !hasItem) return
    hideTimer.current = window.setTimeout(() => {
      if (!hovered.current) clearItemDisplay().catch(() => {})
    }, hideSecs * 1000)
  }, [hideSecs, hasItem])

  useEffect(() => {
    armHide()
    return () => { if (hideTimer.current) window.clearTimeout(hideTimer.current) }
  }, [armHide, display.shown])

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
  }

  return (
    <div
      {...rootInteractionProps}
      onMouseEnter={(e) => {
        hovered.current = true
        if (hideTimer.current) window.clearTimeout(hideTimer.current)
        rootInteractionProps.onMouseEnter?.(e)
      }}
      onMouseLeave={(e) => {
        hovered.current = false
        armHide()
        rootInteractionProps.onMouseLeave?.(e)
      }}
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
          opacity: chrome ? 1 : 0,
          pointerEvents: chrome ? 'auto' : 'none',
          transition: 'opacity 0.4s ease',
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: 5 }}>
          <Info size={11} style={{ color: '#38bdf8' }} />
          <span style={{ fontSize: 11, fontWeight: 700, color: 'rgba(255,255,255,0.8)' }}>Item Info</span>
        </div>
        <div className="no-drag" style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
          <CollapseToggle collapsed={collapsed} onToggle={toggleCollapsed} summary={collapsedSummary} />
          {display.item && (
            <CopyItemLinkButton id={display.item.id} name={display.item.name} size={11} style={headerBtn} />
          )}
          {hasItem && (
            <button
              onClick={() => { clearItemDisplay().catch(() => {}) }}
              style={headerBtn}
              title="Clear the item"
            >
              <Trash2 size={11} />
            </button>
          )}
          <OverlayLockButton locked={locked} onToggle={toggleLocked} />
          <button
            onClick={() => window.electron?.overlay?.closeItemInfo()}
            style={{ ...headerBtn, fontSize: 11 }}
            title="Close overlay"
          >
            ×
          </button>
        </div>
      </div>

      <ActiveCharacterProvider>
        <ActiveCharacterSync />
        <AppNavigateContext.Provider value={openRouteInMain}>
          <div className="flex min-h-0 flex-1 flex-col">
            <ItemInfoView {...display} surface="popout" />
          </div>
        </AppNavigateContext.Provider>
      </ActiveCharacterProvider>
    </div>
  )
}
