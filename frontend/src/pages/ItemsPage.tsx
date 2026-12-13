import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useEscapeToClose } from '../hooks/useEscapeToClose'
import { useCachedState, useEntryState } from '../hooks/useCachedState'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { Check, Copy, Filter, Search, X } from 'lucide-react'
import ItemModelPreview from '../components/models/ItemModelPreview'
import MoldPanel from '../components/MoldPanel'
import { searchItems, getItem, getItemSources, getItemQuests, getItemRaw } from '../services/api'
import type { ItemSearchFilter } from '../services/api'
import { findItemHoldings, type ItemHolding } from '../services/itemHoldings'
import type { Item, ItemSourceNPC, ItemSources, ItemForageZone, ItemGroundSpawnZone, ItemQuests } from '../types/item'
import {
  baneBodyLabel,
  baneRaceLabel,
  baneRatioLabel,
  classesLabel,
  effectiveItemTypeLabel,
  inGameItemLink,
  isLoreItem,
  itemTypeLabel,
  priceLabel,
  racesLabel,
  sizeLabel,
  slotsLabel,
  weaponRatioLabel,
  weightLabel,
} from '../lib/itemHelpers'
import { ItemIcon } from '../components/Icon'
import {
  INSTRUMENT_FILTER_ANY, INSTRUMENT_MOD_HINT, INSTRUMENT_TYPES,
  instrumentModOf, instrumentModText, instrumentModValue,
} from '../lib/itemInstrumentMod'
import RawDataModal from '../components/RawDataModal'
import ItemCompareModal from '../components/ItemCompareModal'
import { SourceNPCTable } from '../components/SourceNPCTable'
import { ITEM_SLOTS } from '../lib/itemSlots'
import WishlistStarButton from '../components/WishlistStarButton'
import UpgradeVerdict from '../components/UpgradeVerdict'
import UpgradeBadge from '../components/UpgradeBadge'
import { useUpgradeInfo } from '../hooks/useUpgradeScores'
import VariantLinks from '../components/VariantLinks'
import { ItemTradeskillsTab } from '../components/RecipeView'
import ItemCharactersTab from '../components/ItemCharactersTab'
import ItemQuestsTab, { questsHaveContent } from '../components/ItemQuestsTab'
import SpellEffectRow from '../components/SpellEffectRow'
import { WILDCARD_HINT } from '../lib/textSearch'

// ── Filter definitions ─────────────────────────────────────────────────────────

const ITEM_CLASSES: { value: number; label: string }[] = [
  { value: 1, label: 'Warrior' },
  { value: 2, label: 'Cleric' },
  { value: 4, label: 'Paladin' },
  { value: 8, label: 'Ranger' },
  { value: 16, label: 'Shadow Knight' },
  { value: 32, label: 'Druid' },
  { value: 64, label: 'Monk' },
  { value: 128, label: 'Bard' },
  { value: 256, label: 'Rogue' },
  { value: 512, label: 'Shaman' },
  { value: 1024, label: 'Necromancer' },
  { value: 2048, label: 'Wizard' },
  { value: 4096, label: 'Magician' },
  { value: 8192, label: 'Enchanter' },
  { value: 16384, label: 'Beastlord' },
]

const ITEM_RACES: { value: number; label: string }[] = [
  { value: 1, label: 'Human' },
  { value: 2, label: 'Barbarian' },
  { value: 4, label: 'Erudite' },
  { value: 8, label: 'Wood Elf' },
  { value: 16, label: 'High Elf' },
  { value: 32, label: 'Dark Elf' },
  { value: 64, label: 'Half Elf' },
  { value: 128, label: 'Dwarf' },
  { value: 256, label: 'Troll' },
  { value: 512, label: 'Ogre' },
  { value: 1024, label: 'Halfling' },
  { value: 2048, label: 'Gnome' },
  { value: 4096, label: 'Iksar' },
  { value: 8192, label: 'Vah Shir' },
]

// Values match the EQMacEmu ItemType enum used by Quarm (see itemHelpers).
const ITEM_TYPES: { value: number; label: string }[] = [
  { value: 0, label: '1H Slashing' },
  { value: 1, label: '2H Slashing' },
  { value: 2, label: '1H Piercing' },
  { value: 3, label: '1H Blunt' },
  { value: 4, label: '2H Blunt' },
  { value: 5, label: 'Bow' },
  { value: 7, label: 'Large Throwing' },
  { value: 8, label: 'Shield' },
  { value: 10, label: 'Armor' },
  { value: 11, label: 'Miscellaneous' },
  { value: 14, label: 'Food' },
  { value: 15, label: 'Drink' },
  { value: 17, label: 'Combinable' },
  { value: 19, label: 'Small Throwing' },
  { value: 20, label: 'Spell' },
  { value: 21, label: 'Potion' },
  { value: 27, label: 'Arrow' },
  { value: 29, label: 'Jewelry' },
  { value: 31, label: 'Book' },
  { value: 33, label: 'Key' },
  { value: 35, label: '2H Piercing' },
  { value: 36, label: 'Fishing Pole' },
  { value: 42, label: 'Poison' },
  { value: 45, label: 'Hand to Hand' },
]

interface FilterState {
  race: number
  class: number
  minLevel: string
  maxLevel: string
  slot: number
  itemType: number
  hideNoDrop: boolean
  // 0 = off, INSTRUMENT_FILTER_ANY = any instrument mod, else a bardtype.
  bardType: number
  minHP: string
  minMana: string
  minAC: string
  minSTR: string
  minSTA: string
  minAGI: string
  minDEX: string
  minWIS: string
  minINT: string
  minCHA: string
  minMR: string
  minCR: string
  minDR: string
  minFR: string
  minPR: string
}

const EMPTY_FILTER: FilterState = {
  race: 0, class: 0, minLevel: '', maxLevel: '',
  slot: 0, itemType: -1, hideNoDrop: false, bardType: 0,
  minHP: '', minMana: '', minAC: '',
  minSTR: '', minSTA: '', minAGI: '', minDEX: '',
  minWIS: '', minINT: '', minCHA: '',
  minMR: '', minCR: '', minDR: '', minFR: '', minPR: '',
}

function filterToApiParams(f: FilterState): ItemSearchFilter {
  return {
    race: f.race > 0 ? f.race : undefined,
    class: f.class > 0 ? f.class : undefined,
    minLevel: parseInt(f.minLevel) > 0 ? parseInt(f.minLevel) : undefined,
    maxLevel: parseInt(f.maxLevel) > 0 ? parseInt(f.maxLevel) : undefined,
    slot: f.slot > 0 ? f.slot : undefined,
    itemType: f.itemType >= 0 ? f.itemType : undefined,
    hideNoDrop: f.hideNoDrop || undefined,
    // ?? 0 covers filters cached before this field existed.
    bardType: (f.bardType ?? 0) !== 0 ? f.bardType : undefined,
    minHP: parseInt(f.minHP) > 0 ? parseInt(f.minHP) : undefined,
    minMana: parseInt(f.minMana) > 0 ? parseInt(f.minMana) : undefined,
    minAC: parseInt(f.minAC) > 0 ? parseInt(f.minAC) : undefined,
    minSTR: parseInt(f.minSTR) > 0 ? parseInt(f.minSTR) : undefined,
    minSTA: parseInt(f.minSTA) > 0 ? parseInt(f.minSTA) : undefined,
    minAGI: parseInt(f.minAGI) > 0 ? parseInt(f.minAGI) : undefined,
    minDEX: parseInt(f.minDEX) > 0 ? parseInt(f.minDEX) : undefined,
    minWIS: parseInt(f.minWIS) > 0 ? parseInt(f.minWIS) : undefined,
    minINT: parseInt(f.minINT) > 0 ? parseInt(f.minINT) : undefined,
    minCHA: parseInt(f.minCHA) > 0 ? parseInt(f.minCHA) : undefined,
    minMR: parseInt(f.minMR) > 0 ? parseInt(f.minMR) : undefined,
    minCR: parseInt(f.minCR) > 0 ? parseInt(f.minCR) : undefined,
    minDR: parseInt(f.minDR) > 0 ? parseInt(f.minDR) : undefined,
    minFR: parseInt(f.minFR) > 0 ? parseInt(f.minFR) : undefined,
    minPR: parseInt(f.minPR) > 0 ? parseInt(f.minPR) : undefined,
  }
}

function activeChips(f: FilterState): { key: keyof FilterState; label: string }[] {
  const chips: { key: keyof FilterState; label: string }[] = []
  if (f.race > 0) chips.push({ key: 'race', label: `Race: ${ITEM_RACES.find(r => r.value === f.race)?.label ?? f.race}` })
  if (f.class > 0) chips.push({ key: 'class', label: `Class: ${ITEM_CLASSES.find(c => c.value === f.class)?.label ?? f.class}` })
  if (parseInt(f.minLevel) > 0) chips.push({ key: 'minLevel', label: `Min Lvl: ${f.minLevel}` })
  if (parseInt(f.maxLevel) > 0) chips.push({ key: 'maxLevel', label: `Max Lvl: ${f.maxLevel}` })
  if (f.slot > 0) chips.push({ key: 'slot', label: `Slot: ${ITEM_SLOTS.find(s => s.value === f.slot)?.label ?? f.slot}` })
  if (f.itemType >= 0) chips.push({ key: 'itemType', label: `Type: ${ITEM_TYPES.find(t => t.value === f.itemType)?.label ?? f.itemType}` })
  if (f.hideNoDrop) chips.push({ key: 'hideNoDrop', label: 'Hide NO DROP' })
  if ((f.bardType ?? 0) !== 0) {
    const t = f.bardType === INSTRUMENT_FILTER_ANY
      ? 'Any'
      : INSTRUMENT_TYPES.find((x) => x.value === f.bardType)?.label ?? f.bardType
    chips.push({ key: 'bardType', label: `Instrument: ${t}` })
  }
  if (parseInt(f.minHP) > 0) chips.push({ key: 'minHP', label: `HP ≥ ${f.minHP}` })
  if (parseInt(f.minMana) > 0) chips.push({ key: 'minMana', label: `Mana ≥ ${f.minMana}` })
  if (parseInt(f.minAC) > 0) chips.push({ key: 'minAC', label: `AC ≥ ${f.minAC}` })
  if (parseInt(f.minSTR) > 0) chips.push({ key: 'minSTR', label: `STR ≥ ${f.minSTR}` })
  if (parseInt(f.minSTA) > 0) chips.push({ key: 'minSTA', label: `STA ≥ ${f.minSTA}` })
  if (parseInt(f.minAGI) > 0) chips.push({ key: 'minAGI', label: `AGI ≥ ${f.minAGI}` })
  if (parseInt(f.minDEX) > 0) chips.push({ key: 'minDEX', label: `DEX ≥ ${f.minDEX}` })
  if (parseInt(f.minWIS) > 0) chips.push({ key: 'minWIS', label: `WIS ≥ ${f.minWIS}` })
  if (parseInt(f.minINT) > 0) chips.push({ key: 'minINT', label: `INT ≥ ${f.minINT}` })
  if (parseInt(f.minCHA) > 0) chips.push({ key: 'minCHA', label: `CHA ≥ ${f.minCHA}` })
  if (parseInt(f.minMR) > 0) chips.push({ key: 'minMR', label: `MR ≥ ${f.minMR}` })
  if (parseInt(f.minCR) > 0) chips.push({ key: 'minCR', label: `CR ≥ ${f.minCR}` })
  if (parseInt(f.minDR) > 0) chips.push({ key: 'minDR', label: `DR ≥ ${f.minDR}` })
  if (parseInt(f.minFR) > 0) chips.push({ key: 'minFR', label: `FR ≥ ${f.minFR}` })
  if (parseInt(f.minPR) > 0) chips.push({ key: 'minPR', label: `PR ≥ ${f.minPR}` })
  return chips
}

// ── Filter Modal ───────────────────────────────────────────────────────────────

interface FilterModalProps {
  filter: FilterState
  onChange: (f: FilterState) => void
  onClose: () => void
}

function FilterModal({ filter, onChange, onClose }: FilterModalProps): React.ReactElement {
  useEscapeToClose(onClose)
  const [draft, setDraft] = useState<FilterState>(filter)

  function set<K extends keyof FilterState>(key: K, value: FilterState[K]) {
    setDraft((prev) => ({ ...prev, [key]: value }))
  }

  function apply() {
    onChange(draft)
    onClose()
  }

  function clearAll() {
    setDraft(EMPTY_FILTER)
    onChange(EMPTY_FILTER)
    onClose()
  }

  const selectStyle = {
    backgroundColor: 'var(--color-surface-2)',
    color: 'var(--color-foreground)',
    border: '1px solid var(--color-border)',
  }

  const inputStyle = {
    backgroundColor: 'var(--color-surface-2)',
    color: 'var(--color-foreground)',
    border: '1px solid var(--color-border)',
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-start justify-center pt-16"
      style={{ backgroundColor: 'rgba(0,0,0,0.6)' }}
      onClick={onClose}
    >
      <div
        className="flex w-full max-w-lg flex-col overflow-hidden rounded-lg shadow-2xl"
        style={{ backgroundColor: 'var(--color-surface)', border: '1px solid var(--color-border)', maxHeight: 'calc(100vh - 8rem)' }}
        onClick={(e) => e.stopPropagation()}
      >
        {/* Header */}
        <div
          className="flex items-center justify-between border-b px-4 py-3"
          style={{ borderColor: 'var(--color-border)' }}
        >
          <span className="text-sm font-semibold" style={{ color: 'var(--color-foreground)' }}>
            Filter Items
          </span>
          <button onClick={onClose}>
            <X size={14} style={{ color: 'var(--color-muted)' }} />
          </button>
        </div>

        {/* Body */}
        <div className="flex-1 overflow-y-auto px-4 py-3 flex flex-col gap-4">

          {/* Usability */}
          <section>
            <div className="mb-2 text-[10px] font-semibold uppercase tracking-widest" style={{ color: 'var(--color-muted)' }}>
              Usability
            </div>
            <div className="grid grid-cols-2 gap-2">
              <div className="flex flex-col gap-1">
                <label className="text-[11px]" style={{ color: 'var(--color-muted-foreground)' }}>Race</label>
                <select value={draft.race} onChange={(e) => set('race', Number(e.target.value))} className="rounded px-2 py-1 text-xs outline-none" style={selectStyle}>
                  <option value={0}>Any Race</option>
                  {ITEM_RACES.map((r) => <option key={r.value} value={r.value}>{r.label}</option>)}
                </select>
              </div>
              <div className="flex flex-col gap-1">
                <label className="text-[11px]" style={{ color: 'var(--color-muted-foreground)' }}>Class</label>
                <select value={draft.class} onChange={(e) => set('class', Number(e.target.value))} className="rounded px-2 py-1 text-xs outline-none" style={selectStyle}>
                  <option value={0}>Any Class</option>
                  {ITEM_CLASSES.map((c) => <option key={c.value} value={c.value}>{c.label}</option>)}
                </select>
              </div>
              <div className="flex flex-col gap-1">
                <label className="text-[11px]" style={{ color: 'var(--color-muted-foreground)' }}>Min Level</label>
                <input type="number" min={0} max={255} placeholder="0" value={draft.minLevel} onChange={(e) => set('minLevel', e.target.value)} className="rounded px-2 py-1 text-xs outline-none" style={inputStyle} />
              </div>
              <div className="flex flex-col gap-1">
                <label className="text-[11px]" style={{ color: 'var(--color-muted-foreground)' }}>Max Level</label>
                <input type="number" min={0} max={255} placeholder="0" value={draft.maxLevel} onChange={(e) => set('maxLevel', e.target.value)} className="rounded px-2 py-1 text-xs outline-none" style={inputStyle} />
              </div>
            </div>
          </section>

          {/* Equipment */}
          <section>
            <div className="mb-2 text-[10px] font-semibold uppercase tracking-widest" style={{ color: 'var(--color-muted)' }}>
              Equipment
            </div>
            <div className="grid grid-cols-2 gap-2">
              <div className="flex flex-col gap-1">
                <label className="text-[11px]" style={{ color: 'var(--color-muted-foreground)' }}>Slot</label>
                <select value={draft.slot} onChange={(e) => set('slot', Number(e.target.value))} className="rounded px-2 py-1 text-xs outline-none" style={selectStyle}>
                  <option value={0}>Any Slot</option>
                  {ITEM_SLOTS.map((s) => <option key={s.value} value={s.value}>{s.label}</option>)}
                </select>
              </div>
              <div className="flex flex-col gap-1">
                <label className="text-[11px]" style={{ color: 'var(--color-muted-foreground)' }}>Item Type</label>
                <select value={draft.itemType} onChange={(e) => set('itemType', Number(e.target.value))} className="rounded px-2 py-1 text-xs outline-none" style={selectStyle}>
                  <option value={-1}>Any Type</option>
                  {ITEM_TYPES.map((t) => <option key={t.value} value={t.value}>{t.label}</option>)}
                </select>
              </div>
              <div className="flex flex-col gap-1">
                <label
                  className="text-[11px]"
                  style={{ color: 'var(--color-muted-foreground)' }}
                  title="Bard instrument modifier. Results are sorted by modifier, highest first."
                >
                  Instrument Mod
                </label>
                <select value={draft.bardType ?? 0} onChange={(e) => set('bardType', Number(e.target.value))} className="rounded px-2 py-1 text-xs outline-none" style={selectStyle}>
                  <option value={0}>Off</option>
                  <option value={INSTRUMENT_FILTER_ANY}>Any Instrument</option>
                  {INSTRUMENT_TYPES.map((t) => <option key={t.value} value={t.value}>{t.label}</option>)}
                </select>
              </div>
            </div>
            <label className="mt-2 flex items-center gap-2 text-xs" style={{ color: 'var(--color-muted-foreground)', cursor: 'pointer' }}>
              <input
                type="checkbox"
                checked={draft.hideNoDrop}
                onChange={(e) => set('hideNoDrop', e.target.checked)}
              />
              Hide NO DROP items
            </label>
          </section>

          {/* Stats */}
          <section>
            <div className="mb-2 text-[10px] font-semibold uppercase tracking-widest" style={{ color: 'var(--color-muted)' }}>
              Min Stats
            </div>
            <div className="grid grid-cols-3 gap-2">
              {(
                [
                  ['minHP', 'HP'], ['minMana', 'Mana'], ['minAC', 'AC'],
                  ['minSTR', 'STR'], ['minSTA', 'STA'], ['minAGI', 'AGI'],
                  ['minDEX', 'DEX'], ['minWIS', 'WIS'], ['minINT', 'INT'],
                  ['minCHA', 'CHA'],
                ] as [keyof FilterState, string][]
              ).map(([key, label]) => (
                <div key={key} className="flex flex-col gap-1">
                  <label className="text-[11px]" style={{ color: 'var(--color-muted-foreground)' }}>{label}</label>
                  <input
                    type="number" min={0} placeholder="0"
                    value={draft[key] as string}
                    onChange={(e) => set(key, e.target.value)}
                    className="rounded px-2 py-1 text-xs outline-none"
                    style={inputStyle}
                  />
                </div>
              ))}
            </div>
          </section>

          {/* Resists */}
          <section>
            <div className="mb-2 text-[10px] font-semibold uppercase tracking-widest" style={{ color: 'var(--color-muted)' }}>
              Min Resists
            </div>
            <div className="grid grid-cols-3 gap-2">
              {(
                [
                  ['minMR', 'Magic'], ['minCR', 'Cold'], ['minDR', 'Disease'],
                  ['minFR', 'Fire'], ['minPR', 'Poison'],
                ] as [keyof FilterState, string][]
              ).map(([key, label]) => (
                <div key={key} className="flex flex-col gap-1">
                  <label className="text-[11px]" style={{ color: 'var(--color-muted-foreground)' }}>{label}</label>
                  <input
                    type="number" min={0} placeholder="0"
                    value={draft[key] as string}
                    onChange={(e) => set(key, e.target.value)}
                    className="rounded px-2 py-1 text-xs outline-none"
                    style={inputStyle}
                  />
                </div>
              ))}
            </div>
          </section>
        </div>

        {/* Footer */}
        <div
          className="flex items-center justify-between border-t px-4 py-3"
          style={{ borderColor: 'var(--color-border)' }}
        >
          <button
            onClick={clearAll}
            className="text-xs"
            style={{ color: 'var(--color-muted)' }}
          >
            Clear All
          </button>
          <button
            onClick={apply}
            className="rounded px-3 py-1.5 text-xs font-medium"
            style={{ backgroundColor: 'var(--color-primary)', color: 'var(--color-primary-foreground)' }}
          >
            Apply Filters
          </button>
        </div>
      </div>
    </div>
  )
}

// ── Search pane ────────────────────────────────────────────────────────────────

interface SearchPaneProps {
  selectedId: number | null
  onSelect: (item: Item) => void
}

const ITEM_PAGE_SIZE = 50

function SearchPane({ selectedId, onSelect }: SearchPaneProps): React.ReactElement {
  const [query, setQuery] = useCachedState('items.query', '')
  const [filter, setFilter] = useCachedState<FilterState>('items.filter', EMPTY_FILTER)
  const [showModal, setShowModal] = useState(false)
  const [items, setItems] = useState<Item[]>([])
  const [total, setTotal] = useState(0)
  const [loading, setLoading] = useState(false)
  const [loadingMore, setLoadingMore] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const debounceRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  // Monotonic token so a slow earlier request can't clobber a newer one.
  // runSearch bumps it; loadMore only reads it, so a query change discards an
  // in-flight "Show more" instead of appending a stale page.
  const seqRef = useRef(0)

  const chips = activeChips(filter)
  const hasFilter = chips.length > 0

  // Upgrade pills on the loaded results, scored in one request (capped so a
  // long "Show more" scroll can't build an unbounded URL).
  const resultIds = useMemo(() => items.slice(0, 500).map((it) => it.id), [items])
  const { scores: upgrades, character: upgradeChar } = useUpgradeInfo(resultIds)

  const runSearch = useCallback((q: string, f: FilterState) => {
    const seq = ++seqRef.current
    setLoading(true)
    setError(null)
    searchItems(q, ITEM_PAGE_SIZE, 0, filterToApiParams(f))
      .then((res) => {
        if (seq !== seqRef.current) return
        setItems(res.items ?? [])
        setTotal(res.total)
      })
      .catch((err: Error) => { if (seq === seqRef.current) setError(err.message) })
      .finally(() => { if (seq === seqRef.current) setLoading(false) })
  }, [])

  const loadMore = useCallback(() => {
    const seq = seqRef.current
    setLoadingMore(true)
    searchItems(query, ITEM_PAGE_SIZE, items.length, filterToApiParams(filter))
      .then((res) => {
        if (seq !== seqRef.current) return
        setItems((prev) => [...prev, ...(res.items ?? [])])
        setTotal(res.total)
      })
      .catch((err: Error) => { if (seq === seqRef.current) setError(err.message) })
      .finally(() => { if (seq === seqRef.current) setLoadingMore(false) })
  }, [query, filter, items.length])

  useEffect(() => {
    if (debounceRef.current) clearTimeout(debounceRef.current)
    debounceRef.current = setTimeout(() => runSearch(query, filter), 300)
    return () => {
      if (debounceRef.current) clearTimeout(debounceRef.current)
    }
  }, [query, filter, runSearch])

  useEffect(() => {
    runSearch(query, filter)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [runSearch])

  const hasMore = !loading && items.length < total

  function dismissChip(key: keyof FilterState) {
    setFilter((prev) => ({ ...prev, [key]: EMPTY_FILTER[key] }))
  }

  return (
    <div
      className="flex w-72 shrink-0 flex-col border-r"
      style={{ borderColor: 'var(--color-border)' }}
    >
      {/* Search + filter button row */}
      <div
        className="flex items-center gap-2 border-b px-3 py-2"
        style={{ borderColor: 'var(--color-border)' }}
      >
        <Search size={14} style={{ color: 'var(--color-muted)' }} className="shrink-0" />
        <input
          type="text"
          className="flex-1 bg-transparent text-sm outline-none placeholder:text-(--color-muted)"
          style={{ color: 'var(--color-foreground)' }}
          placeholder="Search items…"
          title={WILDCARD_HINT}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          spellCheck={false}
        />
        {query && (
          <button onClick={() => setQuery('')} className="shrink-0">
            <X size={12} style={{ color: 'var(--color-muted)' }} />
          </button>
        )}
        <button
          onClick={() => setShowModal(true)}
          title="Filter"
          className="shrink-0 rounded p-0.5 transition-colors"
          style={{
            color: hasFilter ? 'var(--color-primary)' : 'var(--color-muted)',
            backgroundColor: hasFilter ? 'color-mix(in srgb, var(--color-primary) 15%, transparent)' : 'transparent',
          }}
        >
          <Filter size={14} />
        </button>
      </div>

      {/* Active filter chips */}
      {chips.length > 0 && (
        <div
          className="flex flex-wrap gap-1 border-b px-3 py-2"
          style={{ borderColor: 'var(--color-border)' }}
        >
          {chips.map((chip) => (
            <span
              key={chip.key}
              className="flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-medium"
              style={{
                backgroundColor: 'color-mix(in srgb, var(--color-primary) 15%, transparent)',
                color: 'var(--color-primary)',
                border: '1px solid color-mix(in srgb, var(--color-primary) 30%, transparent)',
              }}
            >
              {chip.label}
              <button onClick={() => dismissChip(chip.key)} className="shrink-0 leading-none">
                <X size={10} />
              </button>
            </span>
          ))}
          <button
            onClick={() => setFilter(EMPTY_FILTER)}
            className="text-[10px]"
            style={{ color: 'var(--color-muted)' }}
          >
            Clear all
          </button>
        </div>
      )}

      {/* Result count */}
      <div
        className="border-b px-3 py-1.5 text-[11px]"
        style={{ borderColor: 'var(--color-border)', color: 'var(--color-muted)' }}
      >
        {loading
          ? 'Searching…'
          : error
            ? 'Error'
            : items.length < total
              ? `${items.length.toLocaleString()} of ${total.toLocaleString()} items`
              : `${total.toLocaleString()} items`}
      </div>

      {/* Results list */}
      <div className="flex-1 overflow-y-auto">
        {error && (
          <p className="px-3 py-4 text-xs" style={{ color: 'var(--color-destructive)' }}>
            {error}
          </p>
        )}
        {!error &&
          items.map((item) => (
            <button
              key={item.id}
              onClick={() => onSelect(item)}
              className="flex w-full items-center gap-2.5 px-3 py-2 text-left transition-colors"
              style={{
                backgroundColor:
                  selectedId === item.id ? 'var(--color-surface-2)' : 'transparent',
                borderLeft:
                  selectedId === item.id
                    ? '2px solid var(--color-primary)'
                    : '2px solid transparent',
              }}
            >
              <ItemIcon id={item.icon} name={item.name} size={28} />
              <div className="min-w-0 flex-1">
                <div
                  className="truncate text-sm font-medium"
                  style={{
                    color:
                      selectedId === item.id
                        ? 'var(--color-primary)'
                        : 'var(--color-foreground)',
                  }}
                >
                  {item.name}
                </div>
                <div className="mt-0.5 text-[11px]" style={{ color: 'var(--color-muted)' }}>
                  {effectiveItemTypeLabel(item.item_class, item.item_type)}
                  {item.req_level > 0 && ` · Req ${item.req_level}`}
                  {(filter.bardType ?? 0) !== 0 && instrumentModOf(item) &&
                    ` · ${instrumentModText(instrumentModOf(item)!)}`}
                </div>
              </div>
              {upgrades.get(item.id) && (
                <UpgradeBadge upgrade={upgrades.get(item.id)!} character={upgradeChar} compact />
              )}
            </button>
          ))}
        {hasMore && (
          <div className="px-3 py-2">
            <button
              onClick={loadMore}
              disabled={loadingMore}
              className="w-full rounded border py-1.5 text-xs font-medium transition-colors disabled:opacity-50"
              style={{
                backgroundColor: 'var(--color-surface)',
                borderColor: 'var(--color-border)',
                color: 'var(--color-muted-foreground)',
              }}
            >
              {loadingMore ? 'Loading…' : `Show more (${(total - items.length).toLocaleString()} remaining)`}
            </button>
          </div>
        )}
      </div>

      {showModal && (
        <FilterModal
          filter={filter}
          onChange={setFilter}
          onClose={() => setShowModal(false)}
        />
      )}
    </div>
  )
}

// ── Detail panel ───────────────────────────────────────────────────────────────

interface StatRowProps {
  label: string
  value: React.ReactNode
}

function StatRow({ label, value }: StatRowProps): React.ReactElement {
  return (
    <div className="flex justify-between gap-3 py-0.5 text-sm">
      <span className="shrink-0" style={{ color: 'var(--color-muted-foreground)' }}>{label}</span>
      <span className="min-w-0 break-words text-right" style={{ color: 'var(--color-foreground)' }}>{value}</span>
    </div>
  )
}

interface SectionProps {
  title: string
  children: React.ReactNode
}

function Section({ title, children }: SectionProps): React.ReactElement {
  return (
    <div>
      <div
        className="mb-1 text-[10px] font-semibold uppercase tracking-widest"
        style={{ color: 'var(--color-muted)' }}
      >
        {title}
      </div>
      <div
        className="rounded border px-3 py-1"
        style={{
          backgroundColor: 'var(--color-surface)',
          borderColor: 'var(--color-border)',
        }}
      >
        {children}
      </div>
    </div>
  )
}

function EmptyTabMessage({ message }: { message: string }): React.ReactElement {
  return (
    <p className="py-4 text-sm" style={{ color: 'var(--color-muted)' }}>{message}</p>
  )
}

// ── Tab: Overview ──────────────────────────────────────────────────────────────

interface OverviewTabProps {
  item: Item
  copied: boolean
  onCopy: () => void
  sources: ItemSources | null
}

function OverviewTab({ item, copied, onCopy, sources }: OverviewTabProps): React.ReactElement {
  const flags: string[] = []
  if (item.magic) flags.push('MAGIC')
  if (isLoreItem(item.lore)) flags.push('LORE')
  if (item.nodrop === 0) flags.push('NO DROP')
  if (item.norent === 0) flags.push('NO RENT')

  const hasCombat = item.damage > 0 || item.ac > 0
  const hasBane = item.bane_amt > 0 || item.bane_body > 0 || item.bane_race > 0
  const hasStats =
    item.hp > 0 || item.mana > 0 || item.str > 0 || item.sta > 0 || item.agi > 0 ||
    item.dex > 0 || item.wis > 0 || item.int > 0 || item.cha > 0
  const hasResists = item.mr > 0 || item.cr > 0 || item.dr > 0 || item.fr > 0 || item.pr > 0
  const instrumentMod = instrumentModOf(item)
  const hasEffects =
    (item.click_effect > 0 && !!item.click_name) ||
    (item.proc_effect > 0 && !!item.proc_name) ||
    (item.worn_effect > 0 && !!item.worn_name) ||
    (item.focus_effect > 0 && !!item.focus_name) ||
    (item.scroll_effect > 0 && !!item.scroll_name)

  return (
    <div className="flex flex-col gap-3">
      {/* Item header in tab */}
      <div>
        <div className="flex items-start justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-sm" style={{ color: 'var(--color-muted-foreground)' }}>
              {effectiveItemTypeLabel(item.item_class, item.item_type)}
            </span>
            {flags.map((f) => (
              <span
                key={f}
                className="rounded px-1.5 py-0.5 text-[10px] font-semibold uppercase tracking-wide"
                style={{
                  backgroundColor: 'var(--color-surface-2)',
                  color: 'var(--color-primary)',
                  border: '1px solid var(--color-border)',
                }}
              >
                {f}
              </span>
            ))}
          </div>
          <button
            onClick={onCopy}
            title="Copy In-Game Link"
            className="flex shrink-0 items-center gap-1.5 rounded border px-2 py-1 text-[11px] font-medium transition-colors"
            style={{
              backgroundColor: 'var(--color-surface)',
              borderColor: 'var(--color-border)',
              color: copied ? 'var(--color-primary)' : 'var(--color-muted-foreground)',
            }}
          >
            {copied ? <Check size={12} /> : <Copy size={12} />}
            {copied ? 'Copied!' : 'Copy Link'}
          </button>
        </div>
        {item.lore && (
          <p className="mt-1.5 text-xs italic" style={{ color: 'var(--color-muted-foreground)' }}>
            {item.lore.startsWith('*') ? item.lore.slice(1) : item.lore}
          </p>
        )}
      </div>

      <MoldPanel sources={sources} />

      {hasCombat && (
        <Section title="Combat">
          {item.damage > 0 && (
            <StatRow label="Damage / Delay" value={weaponRatioLabel(item.damage, item.delay)} />
          )}
          {item.range > 0 && <StatRow label="Range" value={item.range} />}
          {item.ac > 0 && <StatRow label="AC" value={item.ac} />}
        </Section>
      )}

      {hasBane && (
        <Section title="Bane Damage">
          {item.bane_amt > 0 && <StatRow label="Bane Damage" value={baneRatioLabel(item.damage, item.delay, item.bane_amt)} />}
          {item.bane_body > 0 && <StatRow label="Bane vs Body" value={baneBodyLabel(item.bane_body)} />}
          {item.bane_race > 0 && <StatRow label="Bane vs Race" value={baneRaceLabel(item.bane_race)} />}
        </Section>
      )}

      {hasStats && (
        <Section title="Stats">
          {item.hp > 0 && <StatRow label="HP" value={`+${item.hp}`} />}
          {item.mana > 0 && <StatRow label="Mana" value={`+${item.mana}`} />}
          {item.str > 0 && <StatRow label="STR" value={`+${item.str}`} />}
          {item.sta > 0 && <StatRow label="STA" value={`+${item.sta}`} />}
          {item.agi > 0 && <StatRow label="AGI" value={`+${item.agi}`} />}
          {item.dex > 0 && <StatRow label="DEX" value={`+${item.dex}`} />}
          {item.wis > 0 && <StatRow label="WIS" value={`+${item.wis}`} />}
          {item.int > 0 && <StatRow label="INT" value={`+${item.int}`} />}
          {item.cha > 0 && <StatRow label="CHA" value={`+${item.cha}`} />}
        </Section>
      )}

      {hasResists && (
        <Section title="Resists">
          {item.mr > 0 && <StatRow label="Magic" value={`+${item.mr}`} />}
          {item.cr > 0 && <StatRow label="Cold" value={`+${item.cr}`} />}
          {item.dr > 0 && <StatRow label="Disease" value={`+${item.dr}`} />}
          {item.fr > 0 && <StatRow label="Fire" value={`+${item.fr}`} />}
          {item.pr > 0 && <StatRow label="Poison" value={`+${item.pr}`} />}
        </Section>
      )}

      {instrumentMod && (
        <Section title="Instrument Mod">
          <StatRow
            label={instrumentMod.skill}
            value={
              <span title={INSTRUMENT_MOD_HINT}>
                {instrumentModValue(instrumentMod)}
              </span>
            }
          />
        </Section>
      )}

      {hasEffects && (
        <Section title="Effects">
          {item.scroll_effect > 0 && item.scroll_name && (
            <SpellEffectRow label="Teaches" spellId={item.scroll_effect} name={item.scroll_name} />
          )}
          {item.click_effect > 0 && item.click_name && (
            <SpellEffectRow label="Click" spellId={item.click_effect} name={item.click_name} />
          )}
          {item.click_effect > 0 && item.max_charges > 0 && (
            <StatRow label="Charges" value={item.max_charges} />
          )}
          {item.proc_effect > 0 && item.proc_name && (
            <SpellEffectRow label="Proc" spellId={item.proc_effect} name={item.proc_name} />
          )}
          {item.worn_effect > 0 && item.worn_name && (
            <SpellEffectRow label="Worn" spellId={item.worn_effect} name={item.worn_name} effectsOnly />
          )}
          {item.focus_effect > 0 && item.focus_name && (
            <SpellEffectRow label="Focus" spellId={item.focus_effect} name={item.focus_name} effectsOnly />
          )}
        </Section>
      )}

      <Section title="Restrictions">
        {item.req_level > 0 && <StatRow label="Required Level" value={item.req_level} />}
        {item.rec_level > 0 && <StatRow label="Recommended Level" value={item.rec_level} />}
        <StatRow label="Slots" value={slotsLabel(item.slots)} />
        <StatRow label="Classes" value={classesLabel(item.classes)} />
        <StatRow label="Races" value={racesLabel(item.races)} />
      </Section>

      <Section title="Info">
        <StatRow label="Weight" value={weightLabel(item.weight)} />
        <StatRow label="Size" value={sizeLabel(item.size)} />
        {item.stackable > 0 && item.stack_size > 1 && (
          <StatRow label="Stack Size" value={item.stack_size} />
        )}
        {item.item_class === 1 && (
          <>
            <StatRow label="Bag Slots" value={item.bag_slots} />
            <StatRow label="Bag Size" value={sizeLabel(item.bag_size)} />
          </>
        )}
        {item.price > 0 && <StatRow label="Value" value={priceLabel(item.price)} />}
        <StatRow label="Item ID" value={item.id} />
      </Section>

      <VariantLinks base="/items" variantIds={item.variant_ids} canonicalId={item.canonical_id} />
    </div>
  )
}

// ── Tab: Drops From ────────────────────────────────────────────────────────────

function DropsFromTab({ drops }: { drops: ItemSourceNPC[] }): React.ReactElement {
  if (drops.length === 0) return <EmptyTabMessage message="No drop sources found." />
  // Drops default to best rate first — the question here is "where is this most
  // likely to come from", not "where is it".
  const showLootLevel = drops.some((d) => (d.min_looter_level ?? 0) > 0)
  return (
    <SourceNPCTable
      npcs={drops}
      showRate
      showLootLevel={showLootLevel}
      defaultSort={{ key: 'rate', dir: 'desc' }}
    />
  )
}

// ── Tab: Purchased From ────────────────────────────────────────────────────────

function PurchasedFromTab({ merchants }: { merchants: ItemSourceNPC[] }): React.ReactElement {
  if (merchants.length === 0) return <EmptyTabMessage message="Not sold by any merchant." />
  // Vendors default to zone — the question is "which vendor can I actually get
  // to", so grouping by zone beats the old NPC-name ordering.
  return <SourceNPCTable npcs={merchants} defaultSort={{ key: 'zone', dir: 'asc' }} />
}

// ── Tab: Foraged From ──────────────────────────────────────────────────────────

function ForagedFromTab({ zones }: { zones: ItemForageZone[] }): React.ReactElement {
  const navigate = useNavigate()
  if (zones.length === 0) return <EmptyTabMessage message="Not forageable in any zone." />
  return (
    <div>
      {zones.map((fz, i) => (
        <div key={i} className="flex items-center justify-between gap-3 py-0.5 text-sm">
          <button
            onClick={() => navigate(`/zones?select=${fz.zone_short_name}`)}
            className="min-w-0 truncate text-left underline decoration-dotted"
            style={{ color: 'var(--color-primary)' }}
          >
            {fz.zone_name || fz.zone_short_name}
          </button>
          {fz.chance > 0 && (
            <span className="shrink-0 text-xs" style={{ color: 'var(--color-muted-foreground)' }}>
              {fz.chance}%
            </span>
          )}
        </div>
      ))}
    </div>
  )
}

// ── Tab: Ground Spawns ─────────────────────────────────────────────────────────

function GroundSpawnsTab({ spawns }: { spawns: ItemGroundSpawnZone[] }): React.ReactElement {
  const navigate = useNavigate()
  if (spawns.length === 0) return <EmptyTabMessage message="No ground spawns found." />
  return (
    <div>
      {spawns.map((gs, i) => (
        <div key={i} className="flex items-center justify-between gap-3 py-0.5 text-sm">
          <button
            onClick={() => navigate(`/zones?select=${gs.zone_short_name}`)}
            className="min-w-0 truncate text-left underline decoration-dotted"
            style={{ color: 'var(--color-primary)' }}
          >
            {gs.zone_name || gs.zone_short_name}
          </button>
          <span className="shrink-0 text-xs" style={{ color: 'var(--color-muted)' }}>
            {gs.name}
          </span>
        </div>
      ))}
    </div>
  )
}

// ── Detail panel ───────────────────────────────────────────────────────────────

type ItemTabKey = 'overview' | 'drops' | 'merchants' | 'forage' | 'ground-spawns' | 'tradeskills' | 'quests' | 'characters'

const ITEM_TABS: { key: ItemTabKey; label: string }[] = [
  { key: 'overview', label: 'Overview' },
  { key: 'drops', label: 'Drops From' },
  { key: 'merchants', label: 'Purchased From' },
  { key: 'forage', label: 'Foraged From' },
  { key: 'ground-spawns', label: 'Ground Spawns' },
  { key: 'tradeskills', label: 'Tradeskills' },
  { key: 'quests', label: 'Quests' },
  { key: 'characters', label: 'Characters' },
]

function visibleItemTabs(
  sources: ItemSources | null,
  quests: ItemQuests | null,
  holdings: ItemHolding[],
): { key: ItemTabKey; label: string }[] {
  return ITEM_TABS.filter((tab) => {
    switch (tab.key) {
      case 'overview': return true
      case 'drops': return (sources?.drops?.length ?? 0) > 0
      case 'merchants': return (sources?.merchants?.length ?? 0) > 0
      case 'forage': return (sources?.forage_zones?.length ?? 0) > 0
      case 'ground-spawns': return (sources?.ground_spawns?.length ?? 0) > 0
      case 'tradeskills': return (sources?.tradeskills?.length ?? 0) > 0
      case 'quests': return questsHaveContent(quests)
      case 'characters': return holdings.length > 0
    }
  })
}

interface DetailPanelProps {
  item: Item | null
}

function DetailPanel({ item }: DetailPanelProps): React.ReactElement {
  const [sources, setSources] = useState<ItemSources | null>(null)
  const [quests, setQuests] = useState<ItemQuests | null>(null)
  const [holdings, setHoldings] = useState<ItemHolding[]>([])
  // The open tab is remembered per history entry so Back lands on it again.
  const [activeTab, setActiveTab] = useEntryState<ItemTabKey>(`item-tab:${item?.id ?? 0}`, 'overview')
  const [copied, setCopied] = useState(false)
  const [rawOpen, setRawOpen] = useState(false)
  const [compareOpen, setCompareOpen] = useState(false)
  const rawFetcher = useCallback(() => getItemRaw(item!.id), [item?.id])

  useEffect(() => {
    setHoldings([])
    setQuests(null)
    if (!item) { setSources(null); return }
    let cancelled = false
    getItemSources(item.id)
      .then((s) => { if (!cancelled) setSources(s) })
      .catch(() => { if (!cancelled) setSources({ drops: [], merchants: [], forage_zones: [], ground_spawns: [], tradeskills: [] }) })
    getItemQuests(item.id)
      .then((q) => { if (!cancelled) setQuests(q) })
      .catch(() => { if (!cancelled) setQuests({ walkthrough: [], used_in: [] }) })
    findItemHoldings(item.id)
      .then((h) => { if (!cancelled) setHoldings(h) })
      .catch(() => { if (!cancelled) setHoldings([]) })
    return () => { cancelled = true }
  }, [item?.id])

  function copyIngameLink() {
    if (!item) return
    navigator.clipboard.writeText(inGameItemLink(item.id, item.name)).then(() => {
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    })
  }

  if (!item) {
    return (
      <div className="flex flex-1 items-center justify-center">
        <p className="text-sm" style={{ color: 'var(--color-muted)' }}>
          Select an item to view details
        </p>
      </div>
    )
  }

  return (
    <div className="flex flex-1 flex-col overflow-hidden">
      {/* Header */}
      <div
        className="shrink-0 border-b px-5 pt-4 pb-0"
        style={{ borderColor: 'var(--color-border)' }}
      >
        <div className="flex items-center gap-3">
          <ItemIcon id={item.icon} name={item.name} size={40} />
          <h2 className="text-xl font-bold leading-tight" style={{ color: 'var(--color-primary)' }}>
            {item.name}
          </h2>
          <WishlistStarButton item={item} size={20} />
          <button
            onClick={() => setCompareOpen(true)}
            className="ml-auto rounded px-2 py-1 text-xs"
            style={{
              backgroundColor: 'var(--color-surface-1)',
              border: '1px solid var(--color-border)',
              color: 'var(--color-muted)',
            }}
            title="Compare with other items"
          >
            Compare
          </button>
          <button
            onClick={() => setRawOpen(true)}
            className="rounded px-2 py-1 text-xs"
            style={{
              backgroundColor: 'var(--color-surface-1)',
              border: '1px solid var(--color-border)',
              color: 'var(--color-muted)',
            }}
            title="View raw database row"
          >
            Raw Data
          </button>
        </div>

        <div className="mt-1.5">
          <UpgradeVerdict itemId={item.id} />
        </div>

        {/* Tabs */}
        <div className="mt-3 flex gap-0 overflow-x-auto">
          {visibleItemTabs(sources, quests, holdings).map((tab) => (
            <button
              key={tab.key}
              onClick={() => setActiveTab(tab.key)}
              className="shrink-0 px-3 py-1.5 text-xs font-medium transition-colors"
              style={{
                color: activeTab === tab.key ? 'var(--color-primary)' : 'var(--color-muted)',
                borderBottom:
                  activeTab === tab.key
                    ? '2px solid var(--color-primary)'
                    : '2px solid transparent',
              }}
            >
              {tab.label}
            </button>
          ))}
        </div>
      </div>

      {/* Tab content */}
      <div className="flex-1 overflow-y-auto px-5 py-4">
        {activeTab === 'overview' && (
          <div className="float-right mb-3 ml-4">
            <ItemModelPreview item={item} />
          </div>
        )}
        {activeTab === 'overview' && (
          <OverviewTab item={item} copied={copied} onCopy={copyIngameLink} sources={sources} />
        )}
        {activeTab === 'drops' && (
          <DropsFromTab drops={sources?.drops ?? []} />
        )}
        {activeTab === 'merchants' && (
          <PurchasedFromTab merchants={sources?.merchants ?? []} />
        )}
        {activeTab === 'forage' && (
          <ForagedFromTab zones={sources?.forage_zones ?? []} />
        )}
        {activeTab === 'ground-spawns' && (
          <GroundSpawnsTab spawns={sources?.ground_spawns ?? []} />
        )}
        {activeTab === 'tradeskills' && (
          <ItemTradeskillsTab entries={sources?.tradeskills ?? []} />
        )}
        {activeTab === 'quests' && (
          <ItemQuestsTab quests={quests} />
        )}
        {activeTab === 'characters' && (
          <ItemCharactersTab holdings={holdings} />
        )}
      </div>

      <RawDataModal
        open={rawOpen}
        title={item.name}
        fetcher={rawFetcher}
        onClose={() => setRawOpen(false)}
      />
      <ItemCompareModal
        open={compareOpen}
        initialItem={item}
        onClose={() => setCompareOpen(false)}
      />
    </div>
  )
}

// ── Page ───────────────────────────────────────────────────────────────────────

export default function ItemsPage(): React.ReactElement {
  const [selected, setSelected] = useState<Item | null>(null)
  const [searchParams, setSearchParams] = useSearchParams()

  // Selection is driven by the URL (?select=id) so each pick is its own history
  // entry — Back steps from one selected item to the previously selected one
  // rather than jumping straight to the prior page (issue #9).
  useEffect(() => {
    const id = Number(searchParams.get('select'))
    if (!id) {
      setSelected(null)
      return
    }
    if (selected?.id === id) return // already showing it (set on click)
    let cancelled = false
    getItem(id).then((it) => { if (!cancelled) setSelected(it) }).catch(() => {/* ignore */})
    return () => { cancelled = true }
  }, [searchParams, selected])

  const handleSelect = useCallback(
    (item: Item | null) => {
      setSelected(item)
      setSearchParams(item ? { select: String(item.id) } : {})
    },
    [setSearchParams],
  )

  return (
    <div className="flex h-full" style={{ backgroundColor: 'var(--color-background)' }}>
      <SearchPane selectedId={selected?.id ?? null} onSelect={handleSelect} />
      {/* Key by id so the panel remounts on each pick — secondary state
          (sources/tabs) resets synchronously instead of lingering from the
          previously viewed item and flickering when the new fetch lands. */}
      <DetailPanel key={selected?.id ?? 'none'} item={selected} />
    </div>
  )
}
