/**
 * ItemDetailView — an item's header (icon, name, wishlist, compare) plus the
 * Overview / Drops / Purchased / Forage / Ground Spawns / Tradeskills /
 * Quests / Characters tabs, with their data fetched by item id. Shared by
 * ItemDetailModal and the Item Info overlay (dashboard panel and popout).
 * Links inside go through useAppNavigate, so an overlay window can send them
 * to the main window.
 */
import React, { useEffect, useState } from 'react'
import { Check, Copy } from 'lucide-react'
import { useAppNavigate } from '../hooks/useAppNavigate'
import { getItemSources, getItemQuests } from '../services/api'
import { findItemHoldings, type ItemHolding } from '../services/itemHoldings'
import ItemCharactersTab from './ItemCharactersTab'
import ItemCompareModal from './ItemCompareModal'
import ItemQuestsTab, { questsHaveContent } from './ItemQuestsTab'
import WishlistStarButton from './WishlistStarButton'
import VariantLinks from './VariantLinks'
import type { Item, ItemForageZone, ItemGroundSpawnZone, ItemSourceNPC, ItemSources, ItemQuests } from '../types/item'
import {
  baneBodyLabel,
  baneRaceLabel,
  baneRatioLabel,
  classesLabel,
  effectiveItemTypeLabel,
  inGameItemLink,
  isLikelyRechargeable,
  isLoreItem,
  priceLabel,
  racesLabel,
  sizeLabel,
  slotsLabel,
  weaponRatioLabel,
  weightLabel,
} from '../lib/itemHelpers'
import { mod2List, mod2Value } from '../lib/itemMod2'
import { skillModOf, SKILL_MOD_HINT } from '../lib/itemSkillMod'
import {
  instrumentModOf, instrumentModValue, INSTRUMENT_MOD_HINT,
} from '../lib/itemInstrumentMod'
import { ItemIcon } from './Icon'
import { ItemTradeskillsTab } from './RecipeView'
import { SourceNPCTable } from './SourceNPCTable'
import SpellEffectRow from './SpellEffectRow'
import UpgradeVerdict from './UpgradeVerdict'
import MoldPanel from './MoldPanel'

// ── Shared primitives ──────────────────────────────────────────────────────────

function StatRow({ label, value, title }: { label: string; value: string | number; title?: string }): React.ReactElement {
  return (
    <div className="flex justify-between gap-3 py-0.5 text-sm" title={title}>
      <span className="shrink-0" style={{ color: 'var(--color-muted-foreground)' }}>{label}</span>
      <span className="min-w-0 break-words text-right" style={{ color: 'var(--color-foreground)' }}>{value}</span>
    </div>
  )
}

function Section({ title, children }: { title: string; children: React.ReactNode }): React.ReactElement {
  return (
    <div>
      <div className="mb-1 text-[10px] font-semibold uppercase tracking-widest" style={{ color: 'var(--color-muted)' }}>
        {title}
      </div>
      <div className="rounded border px-3 py-1" style={{ backgroundColor: 'var(--color-surface)', borderColor: 'var(--color-border)' }}>
        {children}
      </div>
    </div>
  )
}

function EmptyTabMessage({ message }: { message: string }): React.ReactElement {
  return <p className="py-4 text-sm" style={{ color: 'var(--color-muted)' }}>{message}</p>
}

// ── Tab content ────────────────────────────────────────────────────────────────

function OverviewTab({ item, copied, onCopy, sources, onNavigate }: {
  item: Item
  copied: boolean
  onCopy: () => void
  sources: ItemSources | null
  onNavigate?: () => void
}): React.ReactElement {
  const flags: string[] = []
  if (item.magic) flags.push('MAGIC')
  if (isLoreItem(item.lore)) flags.push('LORE')
  if (item.nodrop === 0) flags.push('NO DROP')
  if (item.norent === 0) flags.push('NO RENT')

  const hasCombat = item.damage > 0 || item.ac > 0
  const hasBane = item.bane_amt > 0 || item.bane_body > 0 || item.bane_race > 0
  const hasStats = item.hp > 0 || item.mana > 0 || item.str > 0 || item.sta > 0 || item.agi > 0 || item.dex > 0 || item.wis > 0 || item.int > 0 || item.cha > 0
  const hasResists = item.mr > 0 || item.cr > 0 || item.dr > 0 || item.fr > 0 || item.pr > 0
  const mod2 = mod2List(item)
  const skillMod = skillModOf(item)
  const instrumentMod = instrumentModOf(item)
  const hasEffects =
    (item.click_effect > 0 && !!item.click_name) ||
    (item.proc_effect > 0 && !!item.proc_name) ||
    (item.worn_effect > 0 && !!item.worn_name) ||
    (item.focus_effect > 0 && !!item.focus_name) ||
    (item.scroll_effect > 0 && !!item.scroll_name)

  return (
    <div className="flex flex-col gap-3">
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
                style={{ backgroundColor: 'var(--color-surface-2)', color: 'var(--color-primary)', border: '1px solid var(--color-border)' }}
              >
                {f}
              </span>
            ))}
          </div>
          <button
            onClick={onCopy}
            title="Copy In-Game Link"
            className="flex shrink-0 items-center gap-1.5 rounded border px-2 py-1 text-[11px] font-medium transition-colors"
            style={{ backgroundColor: 'var(--color-surface)', borderColor: 'var(--color-border)', color: copied ? 'var(--color-primary)' : 'var(--color-muted-foreground)' }}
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

      <MoldPanel sources={sources} onNavigate={onNavigate} />

      {hasCombat && (
        <Section title="Combat">
          {item.damage > 0 && <StatRow label="Damage / Delay" value={weaponRatioLabel(item.damage, item.delay)} />}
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
      {mod2.length > 0 && (
        <Section title="PoP Stats">
          {mod2.map((e) => (
            <StatRow key={e.key} label={e.label} value={mod2Value(e)} title={e.hint} />
          ))}
        </Section>
      )}
      {skillMod && (
        <Section title="Skill Mod">
          <StatRow label={skillMod.skill}
            value={`${skillMod.value > 0 ? '+' : ''}${skillMod.value}%`}
            title={SKILL_MOD_HINT} />
        </Section>
      )}
      {instrumentMod && (
        <Section title="Instrument Mod">
          <StatRow label={instrumentMod.skill}
            value={instrumentModValue(instrumentMod)}
            title={INSTRUMENT_MOD_HINT} />
        </Section>
      )}
      {hasEffects && (
        <Section title="Effects">
          {item.scroll_effect > 0 && item.scroll_name && <SpellEffectRow label="Teaches" spellId={item.scroll_effect} name={item.scroll_name} />}
          {item.click_effect > 0 && item.click_name && <SpellEffectRow label="Click" spellId={item.click_effect} name={item.click_name} />}
          {item.click_effect > 0 && item.max_charges > 0 && (
            <StatRow
              label="Charges"
              value={
                isLikelyRechargeable(item.max_charges, item.click_effect, item.item_type)
                  ? `${item.max_charges} (rechargeable)`
                  : item.max_charges
              }
            />
          )}
          {item.proc_effect > 0 && item.proc_name && <SpellEffectRow label="Proc" spellId={item.proc_effect} name={item.proc_name} />}
          {item.worn_effect > 0 && item.worn_name && (
            <SpellEffectRow
              label="Worn"
              spellId={item.worn_effect}
              name={item.worn_name}
              detail={item.worn_haste_pct && item.worn_haste_pct > 0 ? `+${item.worn_haste_pct}% Haste` : undefined}
              effectsOnly
            />
          )}
          {item.focus_effect > 0 && item.focus_name && <SpellEffectRow label="Focus" spellId={item.focus_effect} name={item.focus_name} effectsOnly />}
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
        {item.stackable > 0 && item.stack_size > 1 && <StatRow label="Stack Size" value={item.stack_size} />}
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

function DropsFromTab({ drops }: { drops: ItemSourceNPC[] }): React.ReactElement {
  if (drops.length === 0) return <EmptyTabMessage message="No drop sources found." />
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

function PurchasedFromTab({ merchants }: { merchants: ItemSourceNPC[] }): React.ReactElement {
  if (merchants.length === 0) return <EmptyTabMessage message="Not sold by any merchant." />
  return <SourceNPCTable npcs={merchants} defaultSort={{ key: 'zone', dir: 'asc' }} />
}

function ForagedFromTab({ zones }: { zones: ItemForageZone[] }): React.ReactElement {
  const navigate = useAppNavigate()
  if (zones.length === 0) return <EmptyTabMessage message="Not forageable in any zone." />
  return (
    <div>
      {zones.map((fz, i) => (
        <div key={i} className="flex items-center justify-between gap-3 py-0.5 text-sm">
          <button onClick={() => navigate(`/zones?select=${fz.zone_short_name}`)} className="min-w-0 truncate text-left underline decoration-dotted" style={{ color: 'var(--color-primary)' }}>
            {fz.zone_name || fz.zone_short_name}
          </button>
          {fz.chance > 0 && <span className="shrink-0 text-xs" style={{ color: 'var(--color-muted-foreground)' }}>{fz.chance}%</span>}
        </div>
      ))}
    </div>
  )
}

function GroundSpawnsTab({ spawns }: { spawns: ItemGroundSpawnZone[] }): React.ReactElement {
  const navigate = useAppNavigate()
  if (spawns.length === 0) return <EmptyTabMessage message="No ground spawns found." />
  return (
    <div>
      {spawns.map((gs, i) => (
        <div key={i} className="flex items-center justify-between gap-3 py-0.5 text-sm">
          <button onClick={() => navigate(`/zones?select=${gs.zone_short_name}`)} className="min-w-0 truncate text-left underline decoration-dotted" style={{ color: 'var(--color-primary)' }}>
            {gs.zone_name || gs.zone_short_name}
          </button>
          <span className="shrink-0 text-xs" style={{ color: 'var(--color-muted)' }}>{gs.name}</span>
        </div>
      ))}
    </div>
  )
}

// ── View ───────────────────────────────────────────────────────────────────────

type TabKey = 'overview' | 'drops' | 'merchants' | 'forage' | 'ground-spawns' | 'tradeskills' | 'quests' | 'characters'

const TABS: { key: TabKey; label: string }[] = [
  { key: 'overview', label: 'Overview' },
  { key: 'drops', label: 'Drops From' },
  { key: 'merchants', label: 'Purchased From' },
  { key: 'forage', label: 'Foraged From' },
  { key: 'ground-spawns', label: 'Ground Spawns' },
  { key: 'tradeskills', label: 'Tradeskills' },
  { key: 'quests', label: 'Quests' },
  { key: 'characters', label: 'Characters' },
]

function visibleTabs(
  sources: ItemSources | null,
  quests: ItemQuests | null,
  holdings: ItemHolding[],
): { key: TabKey; label: string }[] {
  return TABS.filter((tab) => {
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

interface ItemDetailViewProps {
  item: Item
  // Called after a link inside the tabs navigates away (the modal closes).
  onNavigate?: () => void
  // Makes the name a link; without it the name is plain text.
  onTitleClick?: () => void
  // Extra header controls after Compare (the modal's close button).
  headerRight?: React.ReactNode
  // Tighter padding and a smaller title, for overlay panels.
  compact?: boolean
}

export default function ItemDetailView({
  item,
  onNavigate,
  onTitleClick,
  headerRight,
  compact = false,
}: ItemDetailViewProps): React.ReactElement {
  const [sources, setSources] = useState<ItemSources | null>(null)
  const [quests, setQuests] = useState<ItemQuests | null>(null)
  const [holdings, setHoldings] = useState<ItemHolding[]>([])
  const [activeTab, setActiveTab] = useState<TabKey>('overview')
  const [copied, setCopied] = useState(false)
  const [compareOpen, setCompareOpen] = useState(false)

  useEffect(() => {
    setActiveTab('overview')
    setSources(null)
    setQuests(null)
    setHoldings([])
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
  }, [item.id])

  function copyIngameLink() {
    navigator.clipboard.writeText(inGameItemLink(item.id, item.name)).then(() => {
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    })
  }

  const padX = compact ? 'px-3' : 'px-5'

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      {/* Header */}
      <div className={`shrink-0 border-b ${padX} ${compact ? 'pt-2' : 'pt-4'} pb-0`} style={{ borderColor: 'var(--color-border)' }}>
        <div className="flex items-start justify-between gap-2 mb-2">
          <div className="flex items-start gap-3 min-w-0">
            <ItemIcon id={item.icon} name={item.name} size={compact ? 28 : 36} />
            {onTitleClick ? (
              <button
                onClick={onTitleClick}
                className={`text-left ${compact ? 'text-base' : 'text-xl'} font-bold leading-tight underline decoration-dotted underline-offset-4 hover:opacity-80`}
                style={{ color: 'var(--color-primary)' }}
                title="View item details"
              >
                {item.name}
              </button>
            ) : (
              <span className={`${compact ? 'text-base' : 'text-xl'} font-bold leading-tight`} style={{ color: 'var(--color-primary)' }}>
                {item.name}
              </span>
            )}
          </div>
          <div className="shrink-0 mt-0.5 flex items-center gap-2">
            <WishlistStarButton item={item} />
            <button
              onClick={() => setCompareOpen(true)}
              title="Compare with other items"
              className="rounded px-2 py-1 text-[11px] font-medium"
              style={{ backgroundColor: 'var(--color-surface)', border: '1px solid var(--color-border)', color: 'var(--color-muted-foreground)' }}
            >
              Compare
            </button>
            {headerRight}
          </div>
        </div>
        <div className="mb-2 -mt-1">
          <UpgradeVerdict itemId={item.id} />
        </div>
        {/* Tabs */}
        <div className="flex gap-0 overflow-x-auto">
          {visibleTabs(sources, quests, holdings).map((tab) => (
            <button
              key={tab.key}
              onClick={() => setActiveTab(tab.key)}
              className={`shrink-0 ${compact ? 'px-2' : 'px-3'} py-1.5 text-xs font-medium transition-colors`}
              style={{
                color: activeTab === tab.key ? 'var(--color-primary)' : 'var(--color-muted)',
                borderBottom: activeTab === tab.key ? '2px solid var(--color-primary)' : '2px solid transparent',
              }}
            >
              {tab.label}
            </button>
          ))}
        </div>
      </div>

      {/* Tab content */}
      <div className={`flex-1 overflow-y-auto ${padX} ${compact ? 'py-3' : 'py-4'}`}>
        {activeTab === 'overview' && (
          <OverviewTab item={item} copied={copied} onCopy={copyIngameLink}
            sources={sources} onNavigate={onNavigate} />
        )}
        {activeTab === 'drops' && <DropsFromTab drops={sources?.drops ?? []} />}
        {activeTab === 'merchants' && <PurchasedFromTab merchants={sources?.merchants ?? []} />}
        {activeTab === 'forage' && <ForagedFromTab zones={sources?.forage_zones ?? []} />}
        {activeTab === 'ground-spawns' && <GroundSpawnsTab spawns={sources?.ground_spawns ?? []} />}
        {activeTab === 'tradeskills' && <ItemTradeskillsTab entries={sources?.tradeskills ?? []} onNavigate={onNavigate} />}
        {activeTab === 'quests' && <ItemQuestsTab quests={quests} onNavigate={onNavigate} />}
        {activeTab === 'characters' && <ItemCharactersTab holdings={holdings} />}
      </div>

      <ItemCompareModal
        open={compareOpen}
        initialItem={item}
        onClose={() => setCompareOpen(false)}
      />
    </div>
  )
}
