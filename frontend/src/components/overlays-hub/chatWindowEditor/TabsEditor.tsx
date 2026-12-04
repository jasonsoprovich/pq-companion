/**
 * TabsEditor — the Appearance tab's tab list for a chat window in the tabs
 * layout. Automatic (one tab per source) until "Customize tabs" turns the
 * current tabs into an editable list: drag to reorder, rename, recolor,
 * pick each tab's channels and kinds of other line, mute. dnd-kit, not
 * HTML5 drag and drop, which is unreliable in Electron on Windows.
 */
import React, { useEffect, useRef, useState } from 'react'
import {
  DndContext,
  KeyboardSensor,
  PointerSensor,
  closestCenter,
  useSensor,
  useSensors,
  type DragEndEvent,
} from '@dnd-kit/core'
import {
  SortableContext,
  arrayMove,
  sortableKeyboardCoordinates,
  useSortable,
  verticalListSortingStrategy,
} from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'
import { restrictToVerticalAxis } from '@dnd-kit/modifiers'
import { Bell, BellOff, ChevronDown, ChevronRight, GripVertical, Trash2 } from 'lucide-react'
import type { ChatLine, ChatTabDef, ChatWindowDef } from '../../../types/chatWindow'
import { AddButton, Hint, TextInput } from '../customOverlayEditor/fields'
import { ConfirmModal } from '../../ConfirmModal'
import { channelLabel } from '../../../lib/chatWindow'
import {
  MAX_TABS,
  MAX_TAB_NAME_LEN,
  customTabColor,
  materializeTabs,
  moreTabPossible,
  newTabId,
  sourceOffered,
  tabSourceOptions,
} from '../../../lib/chatTabs'

// "Other" alone means every kind; say so next to the kinds.
function sourceLabel(s: string): string {
  return s === 'other' ? 'All other lines' : channelLabel(s)
}

function iconButton(active = false): React.CSSProperties {
  return {
    display: 'flex',
    alignItems: 'center',
    padding: 3,
    borderRadius: 4,
    border: 'none',
    background: 'transparent',
    color: active ? 'var(--color-foreground)' : 'var(--color-muted-foreground)',
    cursor: 'pointer',
  }
}

function TabRow({
  def,
  tab,
  options,
  open,
  onToggleOpen,
  onChange,
  onDelete,
}: {
  def: ChatWindowDef
  tab: ChatTabDef
  options: string[]
  open: boolean
  onToggleOpen: () => void
  onChange: (t: ChatTabDef) => void
  onDelete: () => void
}): React.ReactElement {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({ id: tab.id })
  const color = customTabColor(def, tab)
  const stale = tab.sources.filter((s) => !sourceOffered(def, s))
  const toggleSource = (s: string, on: boolean): void =>
    onChange({ ...tab, sources: on ? [...tab.sources, s] : tab.sources.filter((x) => x !== s) })
  return (
    <div
      ref={setNodeRef}
      className="flex flex-col gap-2 rounded px-2 py-1.5"
      style={{
        transform: CSS.Transform.toString(transform),
        transition,
        backgroundColor: 'var(--color-surface-2)',
        border: '1px solid var(--color-border)',
        opacity: isDragging ? 0.4 : 1,
      }}
    >
      <div className="flex items-center gap-2">
        <span
          {...attributes}
          {...listeners}
          className="cursor-grab touch-none active:cursor-grabbing"
          style={{ color: 'var(--color-muted-foreground)' }}
          title="Drag to reorder"
        >
          <GripVertical size={14} />
        </span>
        <input
          type="color"
          value={color.startsWith('#') ? color : '#ffffff'}
          onChange={(e) => onChange({ ...tab, color: e.target.value })}
          aria-label={`${tab.name} color`}
          title="Tab color"
          style={{ width: 22, height: 18, background: 'transparent', border: 'none' }}
        />
        <TextInput
          value={tab.name}
          onChange={(v) => onChange({ ...tab, name: v.slice(0, MAX_TAB_NAME_LEN) })}
          placeholder="Tab name"
          className="w-32"
        />
        <button
          onClick={onToggleOpen}
          className="flex min-w-0 flex-1 items-center gap-1 text-left text-[11px]"
          style={{ ...iconButton(), color: tab.sources.length ? 'var(--color-muted-foreground)' : 'var(--color-danger)' }}
          title="Pick what this tab shows"
        >
          {open ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
          <span className="truncate">
            {tab.sources.length ? tab.sources.map(sourceLabel).join(', ') : 'Pick what it shows'}
          </span>
        </button>
        {tab.color && (
          <button
            onClick={() => onChange({ ...tab, color: undefined })}
            className="text-[10px] underline"
            style={{ color: 'var(--color-muted-foreground)' }}
            title="Use its first channel's color"
          >
            default color
          </button>
        )}
        <button
          onClick={() => onChange({ ...tab, quiet: tab.quiet ? undefined : true })}
          style={iconButton(!tab.quiet)}
          title={tab.quiet ? 'Notifications off: click to turn on' : 'Notifications on: click to mute'}
          aria-label={tab.quiet ? `Unmute ${tab.name}` : `Mute ${tab.name}`}
        >
          {tab.quiet ? <BellOff size={13} /> : <Bell size={13} />}
        </button>
        <button onClick={onDelete} style={iconButton()} title="Delete tab" aria-label={`Delete ${tab.name}`}>
          <Trash2 size={13} />
        </button>
      </div>
      {open && (
        <div className="flex flex-col gap-1.5 pl-6">
          <div className="grid grid-cols-3 gap-x-3 gap-y-1">
            {options.map((s) => (
              <label key={s} className="flex items-center gap-1.5 text-xs" style={{ color: 'var(--color-foreground)' }}>
                <input type="checkbox" checked={tab.sources.includes(s)} onChange={(e) => toggleSource(s, e.target.checked)} />
                {sourceLabel(s)}
              </label>
            ))}
          </div>
          {stale.length > 0 && (
            <div className="flex flex-wrap items-center gap-1.5">
              {stale.map((s) => (
                <button
                  key={s}
                  onClick={() => toggleSource(s, false)}
                  className="rounded px-1.5 py-px text-[11px] line-through"
                  style={{ backgroundColor: 'var(--color-surface)', color: 'var(--color-muted-foreground)' }}
                  title="The window no longer takes this (Sources tab). Click to remove it from the tab."
                >
                  {sourceLabel(s)}
                </button>
              ))}
            </div>
          )}
          {options.length === 0 && <Hint>Pick sources on the Sources tab first.</Hint>}
          {tab.sources.length === 0 && <Hint>A tab with nothing picked is removed when you save.</Hint>}
        </div>
      )}
    </div>
  )
}

export default function TabsEditor({
  draft,
  setDraft,
  namedChannels,
  lines,
  focus,
}: {
  draft: ChatWindowDef
  setDraft: (d: ChatWindowDef) => void
  namedChannels: string[]
  lines: ChatLine[]
  // Scroll into view on mount ("Edit tabs…" from the popout).
  focus?: boolean
}): React.ReactElement {
  const a = draft.appearance
  const tabs = a.tabs ?? []
  const custom = tabs.length > 0
  const [openId, setOpenId] = useState<string | null>(null)
  const [confirmReset, setConfirmReset] = useState(false)
  const ref = useRef<HTMLDivElement>(null)
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 4 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  )

  useEffect(() => {
    if (focus) ref.current?.scrollIntoView({ block: 'center' })
  }, [focus])

  const setTabs = (next: ChatTabDef[] | undefined): void =>
    setDraft({ ...draft, appearance: { ...a, tabs: next?.length ? next : undefined } })
  const options = tabSourceOptions(draft, namedChannels)

  const onDragEnd = (e: DragEndEvent): void => {
    if (!e.over || e.active.id === e.over.id) return
    const from = tabs.findIndex((t) => t.id === e.active.id)
    const to = tabs.findIndex((t) => t.id === e.over!.id)
    if (from >= 0 && to >= 0) setTabs(arrayMove(tabs, from, to))
  }

  return (
    <div ref={ref} className="flex flex-col gap-2 border-t pt-2" style={{ borderColor: 'var(--color-border)' }}>
      <span className="text-xs font-semibold" style={{ color: 'var(--color-foreground)' }}>Tabs</span>
      {!custom ? (
        <>
          <Hint>
            One tab per source, in a fixed order. Customize to put several channels in one tab (say,
            guild and group together), split other lines by kind, reorder tabs, or mute one.
          </Hint>
          <div>
            <AddButton label="Customize tabs" onClick={() => setTabs(materializeTabs(draft, lines))} />
          </div>
        </>
      ) : (
        <>
          <Hint>
            Drag to reorder. A line shows in every tab that has its channel. The bell turns a tab’s
            glow and count on or off. Lines no tab has go in a “More” tab, which shows up only when
            your tabs leave something out.
          </Hint>
          <DndContext sensors={sensors} collisionDetection={closestCenter} modifiers={[restrictToVerticalAxis]} onDragEnd={onDragEnd}>
            <SortableContext items={tabs.map((t) => t.id)} strategy={verticalListSortingStrategy}>
              <div className="flex flex-col gap-1.5">
                {tabs.map((t, i) => (
                  <TabRow
                    key={t.id}
                    def={draft}
                    tab={t}
                    options={options}
                    open={openId === t.id}
                    onToggleOpen={() => setOpenId(openId === t.id ? null : t.id)}
                    onChange={(next) => setTabs(tabs.map((x, j) => (j === i ? next : x)))}
                    onDelete={() => setTabs(tabs.filter((_, j) => j !== i))}
                  />
                ))}
              </div>
            </SortableContext>
          </DndContext>
          <div className="flex flex-wrap items-center gap-3">
            {tabs.length < MAX_TABS && (
              <AddButton
                label="Add tab"
                onClick={() => {
                  const id = newTabId()
                  setTabs([...tabs, { id, name: 'New tab', sources: [] }])
                  setOpenId(id)
                }}
              />
            )}
            {moreTabPossible(draft, tabs) && (
              <label
                className="flex items-center gap-1.5 text-xs"
                style={{ color: 'var(--color-foreground)' }}
                title="Lines none of your tabs take land in a “More” tab, which appears only when it has lines."
              >
                <input
                  type="checkbox"
                  checked={!!a.more_quiet}
                  onChange={(e) => setDraft({ ...draft, appearance: { ...a, more_quiet: e.target.checked || undefined } })}
                />
                Mute the “More” tab (lines no tab takes)
              </label>
            )}
            <button
              onClick={() => setConfirmReset(true)}
              className="ml-auto text-[11px] underline"
              style={{ color: 'var(--color-muted-foreground)' }}
            >
              Reset to automatic
            </button>
          </div>
        </>
      )}
      {confirmReset && (
        <ConfirmModal
          title="Reset tabs?"
          message="Your tabs go back to one per source. Names, order, colors and mutes are lost."
          confirmLabel="Reset"
          tone="danger"
          onConfirm={() => {
            setConfirmReset(false)
            setDraft({ ...draft, appearance: { ...a, tabs: undefined, more_quiet: undefined } })
          }}
          onCancel={() => setConfirmReset(false)}
        />
      )}
    </div>
  )
}
