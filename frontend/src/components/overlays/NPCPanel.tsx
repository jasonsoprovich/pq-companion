import React, { useCallback, useEffect, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import { Crosshair, AlertTriangle, CheckCircle2, Circle, Database, ExternalLink } from 'lucide-react'
import { useWebSocket } from '../../hooks/useWebSocket'
import { useNPCOverlaySections } from '../../hooks/useNPCOverlaySections'
import { useNPCOverlayView, type NPCOverlayView } from '../../hooks/useNPCOverlayView'
import { useNPCOverlayHiddenItems } from '../../hooks/useNPCOverlayHiddenItems'
import { abilityKey } from '../../lib/npcItemFilters'
import { emphasisStyle, resolveTagStyle } from '../../lib/npcTagStyle'
import { useNPCOutlineMatches } from '../../hooks/useNPCOutlineMatches'
import { useNPCOverlayDisplay } from '../../hooks/useNPCOverlayDisplay'
import { sortByTagOrder, type NPCSectionId } from '../../lib/npcOverlayLayout'
import { useWishlistItemIds } from '../../hooks/useWishlistItemIds'
import { useTargetTimers } from '../../hooks/useTargetTimers'
import { useTargetPlayer } from '../../hooks/useTargetPlayer'
import { useActiveCharacterLevel } from '../../hooks/useActiveCharacterLevel'
import UpgradeBadge from '../UpgradeBadge'
import { useUpgradeInfo } from '../../hooks/useUpgradeScores'
import { useNPCTargetDistance, type NPCTargetDistance } from '../../hooks/useNPCTargetDistance'
import { useLiveValue } from '../../hooks/useLiveValue'
import { LIVE_TTL, STALE_OPACITY, fmtLiveAge } from '../../lib/live'
import { WSEvent } from '../../lib/wsEvents'
import { getOverlayNPCTarget, getLogStatus, getNPCLoot, getNPCFaction, getItem } from '../../services/api'
import {
  className,
  bodyTypeName,
  npcRunSpeedPct,
  npcLevelLabel,
  npcLiveLevelLabel,
  pbaoeReduction,
} from '../../lib/npcHelpers'
import { cleanLootDropLabel, effectiveDropPct, rarityColor } from '../../lib/lootHelpers'
import OverlayWindow from '../OverlayWindow'
import TargetPinButton from '../TargetPinButton'
import CopyTargetStatsButton from '../CopyTargetStatsButton'
import ItemDetailModal from '../ItemDetailModal'
import { ItemIcon } from '../Icon'
import ItemHoverCard from '../ItemHoverCard'
import MoldLootProducts, { yourMoldProduct } from './MoldLootProducts'
import { useActiveCharacterSummary } from '../../hooks/useActiveCharacterLevel'
import { ResistChip } from '../ResistChip'
import NPCCasterSummarySection from './NPCCasterSummarySection'
import NPCDistanceChip from './NPCDistanceChip'
import ZealStaleFrame, { useInZealStaleFrame } from './ZealStaleFrame'
import { NPCOutlineFrame, NPCOutlineLabels } from './NPCOutline'
import TargetTimerList from './TargetTimerList'
import TargetDebuffStrip from './TargetDebuffStrip'
import TargetPlayerCard from './TargetPlayerCard'
import type { TargetState, SpecialAbility, TargetVariant, NPCCasterSummary } from '../../types/overlay'
import { variantSuffix } from '../../types/overlay'
import type { LogTailerStatus } from '../../types/logEvent'
import type { NPC, NPCLootTable, LootDrop, NPCFaction } from '../../types/npc'
import type { Item } from '../../types/item'
import type { NPCOverlaySections, NPCOverlayTagStyle } from '../../types/config'

type View = NPCOverlayView

interface NPCPanelProps {
  defaultX?: number
  defaultY?: number
  defaultWidth?: number
  defaultHeight?: number
  snapGridSize?: number
  onLayoutChange?: (b: { x: number; y: number; width: number; height: number }) => void
}

function ConnPill({ state, status }: { state: string; status: LogTailerStatus | null }): React.ReactElement {
  let color: string
  let label: string
  if (state !== 'open') {
    color = state === 'connecting' ? '#f97316' : '#6b7280'
    label = state === 'connecting' ? 'Connecting…' : 'Disconnected'
  } else if (!status || !status.enabled || !status.file_exists) {
    color = '#f97316'
    label = 'No Log'
  } else {
    color = '#22c55e'
    label = 'Live'
  }
  return (
    <span className="flex items-center gap-1.5 text-xs" style={{ color }}>
      <span className="inline-block h-2 w-2 rounded-full" style={{ backgroundColor: color }} />
      {label}
    </span>
  )
}

function StatusBar({ status }: { status: LogTailerStatus | null }): React.ReactElement {
  if (!status) {
    return (
      <div className="flex items-center gap-2 px-3 py-2 text-xs" style={{ backgroundColor: 'var(--color-surface-2)', color: 'var(--color-muted)', borderBottom: '1px solid var(--color-border)' }}>
        <Circle size={10} />
        Loading status…
      </div>
    )
  }
  if (!status.enabled) {
    return (
      <div className="flex items-center gap-2 px-3 py-2 text-xs" style={{ backgroundColor: 'var(--color-surface-2)', color: '#f97316', borderBottom: '1px solid var(--color-border)' }}>
        <AlertTriangle size={12} />
        Log parsing disabled. Enable in{' '}
        <Link to="/settings" className="underline" style={{ color: 'var(--color-primary)' }}>Settings</Link>.
      </div>
    )
  }
  if (!status.file_exists) {
    return (
      <div className="flex items-center gap-2 px-3 py-2 text-xs" style={{ backgroundColor: 'var(--color-surface-2)', color: '#f97316', borderBottom: '1px solid var(--color-border)' }}>
        <AlertTriangle size={12} />
        Log file not found
      </div>
    )
  }
  return (
    <div className="flex items-center gap-2 px-3 py-2 text-xs" style={{ backgroundColor: 'var(--color-surface-2)', color: '#22c55e', borderBottom: '1px solid var(--color-border)' }}>
      <CheckCircle2 size={12} />
      <span>Tailing log</span>
    </div>
  )
}

function AbilityBadge({
  ability,
  tagStyle,
}: {
  ability: SpecialAbility
  tagStyle: NPCOverlayTagStyle | undefined
}): React.ReactElement {
  const { color, emphasized } = resolveTagStyle(ability.code, tagStyle)
  return (
    <span
      className="rounded px-1.5 py-0.5 text-[10px] font-semibold text-white"
      style={{ backgroundColor: color, ...(emphasized ? emphasisStyle(color) : null) }}
    >
      {ability.name || `Ability ${ability.code}`}
    </span>
  )
}

function hpBarColor(percent: number): string {
  if (percent > 50) return '#22c55e'
  if (percent >= 20) return '#eab308'
  return '#ef4444'
}

function TargetHPBar({ percent, at }: { percent: number; at?: string }): React.ReactElement | null {
  const color = hpBarColor(percent)
  const live = useLiveValue(at, LIVE_TTL.targetHP)
  // A dimmed ZealStaleFrame already says how old everything is.
  const inStaleFrame = useInZealStaleFrame()
  // A corpse's pinned 0% has no stamp and never ages.
  const aged = at ? live.freshness : 'fresh'
  if (aged === 'gone') return null
  const stale = aged === 'stale' && !inStaleFrame
  return (
    <div className="mt-2" style={stale ? { opacity: STALE_OPACITY } : undefined}>
      <div
        className="relative h-2 w-full overflow-hidden rounded"
        style={{ backgroundColor: 'var(--color-surface)' }}
      >
        <div
          className="absolute inset-y-0 left-0 transition-all"
          style={{ width: `${percent}%`, backgroundColor: color, transitionDuration: '150ms' }}
        />
      </div>
      <div className="mt-0.5 text-right text-[10px] tabular-nums" style={{ color: 'var(--color-muted)' }}>
        {stale && <span title="Zeal hasn't updated the target's HP since then">{fmtLiveAge(live.ageMs)} · </span>}
        {percent}% HP
      </div>
    </div>
  )
}

function Stat({ label, value, color }: { label: string; value: string | number; color?: string }): React.ReactElement {
  return (
    <div className="flex flex-col items-center rounded px-2 py-1" style={{ backgroundColor: 'var(--color-surface-2)', minWidth: '3.25rem' }}>
      <span className="text-[9px] font-semibold uppercase tracking-wider" style={{ color: 'var(--color-muted)' }}>{label}</span>
      <span className="text-xs font-semibold tabular-nums" style={{ color: color ?? 'var(--color-foreground)' }}>{value}</span>
    </div>
  )
}

export function ViewToggle({ view, onChange }: { view: View; onChange: (v: View) => void }): React.ReactElement {
  const cls = (active: boolean) =>
    `cursor-pointer rounded px-2 py-0.5 text-[11px] font-semibold transition-colors ${
      active ? 'text-white' : 'text-[color:var(--color-muted-foreground)] hover:text-[color:var(--color-foreground)]'
    }`
  return (
    <div className="inline-flex gap-0.5 rounded p-0.5" style={{ backgroundColor: 'var(--color-surface-2)' }}>
      <button
        className={cls(view === 'stats')}
        style={view === 'stats' ? { backgroundColor: 'var(--color-surface)' } : undefined}
        onClick={() => onChange('stats')}
      >
        Stats
      </button>
      <button
        className={cls(view === 'loot')}
        style={view === 'loot' ? { backgroundColor: 'var(--color-surface)' } : undefined}
        onClick={() => onChange('loot')}
      >
        Loot
      </button>
      <button
        className={cls(view === 'timers')}
        style={view === 'timers' ? { backgroundColor: 'var(--color-surface)' } : undefined}
        onClick={() => onChange('timers')}
      >
        Timers
      </button>
    </div>
  )
}

function LootSection({
  npcId,
  onItemClick,
  wishlistItemIds,
}: {
  npcId: number
  onItemClick: (id: number) => void
  wishlistItemIds: Set<number>
}): React.ReactElement {
  const [loot, setLoot] = useState<NPCLootTable | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState(false)

  useEffect(() => {
    setLoading(true)
    setError(false)
    setLoot(null)
    getNPCLoot(npcId)
      .then(setLoot)
      .catch(() => setError(true))
      .finally(() => setLoading(false))
  }, [npcId])

  // Gear Upgrade Finder scores for the active character, so an upgrade on
  // the table reads at a glance without opening the Gear Upgrades page.
  // A PoP mold's class items are scored too: the mold row shows your piece's
  // upgrade.
  const { scores: upgrades, priority: wantedFocus } = useUpgradeInfo(
    [...(loot?.drops ?? []), ...(loot?.zone_wide_drops ?? [])]
      .flatMap((d) => d.items.flatMap((i) => [i.item_id, ...(i.mold_products ?? []).map((m) => m.item_id)])),
  )
  const classIndex = useActiveCharacterSummary()?.classIndex ?? null

  if (loading) {
    return <p className="px-1 py-1 text-xs" style={{ color: 'var(--color-muted)' }}>Loading loot…</p>
  }
  if (error) {
    return <p className="px-1 py-1 text-xs" style={{ color: 'var(--color-muted)' }}>Failed to load loot.</p>
  }
  const ownDrops = loot?.drops ?? []
  const zoneDrops = loot?.zone_wide_drops ?? []
  if (ownDrops.length === 0 && zoneDrops.length === 0) {
    return <p className="px-1 py-1 text-xs" style={{ color: 'var(--color-muted)' }}>No loot table for this NPC.</p>
  }

  type DropSection = { key: string; label: string | null; drops: LootDrop[] }

  // Group drops by cleaned label so MAGELO-GEN/main tables merge into one
  // unlabeled section and themed tables stay separate. If only a single
  // section results, the heading is suppressed entirely — the items just
  // read as the NPC's loot.
  const groupDrops = (drops: LootDrop[]): DropSection[] => {
    const sections: DropSection[] = []
    const byLabel = new Map<string, DropSection>()
    for (const drop of drops) {
      const label = cleanLootDropLabel(drop.name)
      const key = label ?? '__main__'
      const existing = byLabel.get(key)
      if (existing) {
        existing.drops.push(drop)
      } else {
        const section: DropSection = { key, label, drops: [drop] }
        byLabel.set(key, section)
        sections.push(section)
      }
    }
    return sections
  }

  const renderDropItems = (drops: LootDrop[]) =>
    drops.flatMap((drop) =>
      drop.items.map((item) => {
        const eff = effectiveDropPct(drop, item)
        const wished = wishlistItemIds.has(item.item_id)
        const yourPiece = yourMoldProduct(item.mold_products, classIndex)
        const upgrade = upgrades.get(item.item_id) ?? (yourPiece && upgrades.get(yourPiece.item_id))
        const wanted = wantedFocus.get(item.item_id)
        return (
          <React.Fragment key={`${drop.id}-${item.item_id}`}>
          <button
            onClick={() => onItemClick(item.item_id)}
            className="flex w-full items-center gap-2 border-t py-0.5 pr-1 text-left"
            style={{
              borderColor: 'var(--color-border)',
              // Subtle green cue for wishlisted drops — a left accent + faint
              // tint. The item-name text keeps its rarity color; transparent
              // border when not wished keeps rows from shifting.
              borderLeft: wished ? '2px solid #22c55e' : '2px solid transparent',
              paddingLeft: 4,
              backgroundColor: wished ? 'rgba(34,197,94,0.10)' : 'transparent',
            }}
          >
            <ItemIcon id={item.item_icon} name={item.item_name} size={20} />
            {/* The item card opens on the name text only, not the row. */}
            <span className="flex min-w-0 flex-1">
              <ItemHoverCard
                itemId={item.item_id}
                clickHint={wished ? 'On your wishlist · click to open' : 'Click to open'}
              >
                <span
                  className="max-w-full truncate text-xs underline decoration-dotted"
                  style={{ color: rarityColor(eff) }}
                >
                  {item.item_name}
                </span>
              </ItemHoverCard>
            </span>
            {wanted && (
              <span
                className="shrink-0 rounded px-1 text-[9px] font-semibold"
                style={{ backgroundColor: 'rgba(234,179,8,0.15)', color: '#eab308' }}
                title={`Wanted focus: ${wanted.focus_name} · stats ${wanted.score >= 0 ? '+' : ''}${wanted.score.toFixed(0)} (${wanted.slot_label})`}
              >
                focus
              </span>
            )}
            {upgrade && (
              <UpgradeBadge
                upgrade={upgrade}
                title={yourPiece && !upgrades.get(item.item_id)
                  ? `Makes ${yourPiece.name}, a gear upgrade for your active character (${upgrade.slot_label})`
                  : `Gear upgrade for your active character (${upgrade.slot_label})`}
              />
            )}
            <span className="shrink-0 text-[11px] tabular-nums" style={{ color: 'var(--color-muted)' }}>
              {item.chance.toFixed(1)}%
              {item.multiplier > 1 && ` ×${item.multiplier}`}
            </span>
          </button>
          {item.mold_products && item.mold_products.length > 0 && (
            <MoldLootProducts
              products={item.mold_products}
              classIndex={classIndex}
              onItemClick={onItemClick}
              mutedColor="var(--color-muted)"
              linkColor="var(--color-muted-foreground)"
            />
          )}
          </React.Fragment>
        )
      }),
    )

  const renderSectionHeading = (section: DropSection) => {
    if (!section.label) return null
    // Use the maximum table-level probability across merged drops; in practice
    // these are always either all 100% or a single non-100% value.
    const probability = section.drops.reduce((m, d) => Math.max(m, d.probability), 0)
    const multiplier = section.drops.reduce((m, d) => Math.max(m, d.multiplier), 1)
    return (
      <p className="pb-0.5 text-[10px] font-semibold uppercase tracking-wider" style={{ color: 'var(--color-muted)' }}>
        {section.label}
        {multiplier > 1 ? ` · ×${multiplier}` : ''}
        {probability < 100 ? ` · ${probability}% chance` : ''}
      </p>
    )
  }

  const renderDropList = (drops: LootDrop[]) => {
    const sections = groupDrops(drops)
    if (sections.length === 0) return null
    // Single-section case: drop the heading entirely. Multi-section case:
    // every section gets a heading, and the auto-merged "main" bucket gets a
    // generic "Main drops" label so the items don't read as if they belonged
    // to the themed section above them.
    const showHeadings = sections.length > 1
    return sections.map((section) => {
      const sectionWithLabel: DropSection = showHeadings && !section.label
        ? { ...section, label: 'Main drops' }
        : section
      return (
        <div key={section.key}>
          {showHeadings && renderSectionHeading(sectionWithLabel)}
          {renderDropItems(sectionWithLabel.drops)}
        </div>
      )
    })
  }

  return (
    <div className="flex flex-col gap-2">
      {renderDropList(ownDrops)}
      {zoneDrops.length > 0 && (
        <>
          <p className="pt-1 text-[10px] font-semibold uppercase tracking-wider" style={{ color: 'var(--color-primary)' }}>
            {loot?.zone_wide_label || 'Zone-wide loot'}
          </p>
          {renderDropList(zoneDrops)}
        </>
      )}
    </div>
  )
}

// FactionSection fetches and renders the targeted NPC's faction: its primary
// (standing) faction plus the per-faction hits taken when it's killed. Faction
// is keyed by npc_types.id, which the overlay target already carries, so this
// is a simple per-id fetch like LootSection. Renders nothing while loading or
// when the NPC has no faction so the section stays compact and silent.
function FactionSection({ npcId }: { npcId: number }): React.ReactElement | null {
  const [faction, setFaction] = useState<NPCFaction | null>(null)
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    setFaction(null)
    getNPCFaction(npcId)
      .then((f) => { if (!cancelled) setFaction(f) })
      .catch(() => { if (!cancelled) setFaction(null) })
      .finally(() => { if (!cancelled) setLoading(false) })
    return () => { cancelled = true }
  }, [npcId])

  // Stay silent until we have something worth showing — no loading flash, and
  // no empty heading for the many NPCs that have no faction at all.
  if (loading || !faction) return null
  const hasPrimary = !!faction.primary_faction_name
  if (!hasPrimary && faction.hits.length === 0) return null

  return (
    <div>
      <p className="mb-1 text-[9px] font-semibold uppercase tracking-widest" style={{ color: 'var(--color-muted)' }}>Faction</p>
      {hasPrimary && (
        <p className="mb-1 text-xs" style={{ color: 'var(--color-foreground)' }}>
          {faction.primary_faction_name}
        </p>
      )}
      {faction.hits.length > 0 && (
        <div className="flex flex-wrap gap-1">
          {faction.hits.map((hit) => (
            <span
              key={hit.faction_id}
              className="rounded px-1.5 py-0.5 text-[10px]"
              style={{ backgroundColor: 'var(--color-surface)', color: 'var(--color-muted-foreground)' }}
            >
              {hit.faction_name}
              <span
                className="ml-1"
                style={{
                  color: hit.value > 0 ? '#22c55e' : hit.value < 0 ? '#f87171' : 'var(--color-muted)',
                  fontVariantNumeric: 'tabular-nums',
                }}
              >
                {hit.value > 0 ? `+${hit.value}` : hit.value}
              </span>
            </span>
          ))}
        </div>
      )}
    </div>
  )
}

function NoTarget({ zone }: { zone?: string }): React.ReactElement {
  return (
    <div className="flex flex-1 flex-col items-center justify-center gap-3 p-4">
      <Crosshair size={40} style={{ color: 'var(--color-muted)' }} />
      <p className="text-sm font-medium" style={{ color: 'var(--color-muted-foreground)' }}>No target</p>
      {zone && (
        <p className="text-xs" style={{ color: 'var(--color-muted)' }}>Zone: {zone}</p>
      )}
      <p className="max-w-xs text-center text-xs" style={{ color: 'var(--color-muted)' }}>
        Attack or engage an NPC and its info will appear here automatically.
      </p>
    </div>
  )
}

// OtherVariants shows the non-primary same-name rows behind a disclosure.
// Quarm gives many bosses several rows that all spawn in one zone (a raid boss
// plus low-HP siblings, e.g. Cazic Thule 450k vs 32k); the backend headlines
// the strongest and hands the rest here so they stay reachable without stacking
// full cards and burying the real target. The HP in each label makes the
// distinction obvious. Expanded by default — collapsing hides the other
// variant's loot table (and any wishlist highlight on it), and for raid
// bosses dragged far from their spawn point the backend can't reliably tell
// which row is the actual target, so both loot tables need to be visible
// without an extra click. Key by primary id upstream so state resets when
// the target changes.
function OtherVariants({
  variants,
  sections,
  view,
  onItemClick,
  wishlistItemIds,
  charLevel,
  liveLevel,
  distance,
}: {
  variants: TargetVariant[]
  sections: NPCOverlaySections
  view: View
  onItemClick: (id: number) => void
  wishlistItemIds: Set<number>
  charLevel: number | null
  liveLevel?: number
  distance?: number | null
}): React.ReactElement {
  const [open, setOpen] = useState(true)
  return (
    <div className="flex flex-col gap-2">
      <button
        onClick={() => setOpen((o) => !o)}
        className="self-start rounded px-2 py-1 text-[11px] font-medium"
        style={{
          backgroundColor: 'var(--color-surface-2)',
          border: '1px solid var(--color-border)',
          color: 'var(--color-muted)',
        }}
      >
        {open ? '▾' : '▸'} {variants.length} other DB version{variants.length > 1 ? 's' : ''}
      </button>
      {open &&
        variants.map((v) => (
          <NPCDetails
            key={v.npc.id}
            npc={v.npc}
            // ?? [] because a variant with no abilities used to arrive as JSON
            // null, and reading .length off it threw during render.
            abilities={v.special_abilities ?? []}
            casterSummary={v.caster_summary}
            sections={sections}
            view={view}
            variantLabel={`${className(v.npc.class)} · L${npcLevelLabel(v.npc)} · ${v.npc.hp.toLocaleString()} HP${variantSuffix(v)}`}
            onItemClick={onItemClick}
            wishlistItemIds={wishlistItemIds}
            charLevel={charLevel}
            liveLevel={liveLevel}
            distance={distance}
          />
        ))}
    </div>
  )
}

// NPCDetails renders the stats/loot view for one NPC. Used directly by
// NPCCard for single-variant targets, and looped per variant when the
// target name is ambiguous. variantLabel (when set) prefixes the section
// as a header divider so stacked variant blocks read clearly.
function NPCDetails({
  npc,
  abilities,
  casterSummary,
  sections,
  view,
  variantLabel,
  onItemClick,
  wishlistItemIds,
  charLevel,
  liveLevel,
  distance,
  lootCleared,
}: {
  npc: NPC
  abilities: SpecialAbility[]
  casterSummary?: NPCCasterSummary
  sections: NPCOverlaySections
  view: View
  variantLabel?: string
  // lootCleared: a script copy whose loot is cleared at spawn (see
  // TargetState.loot_cleared). The Loot view shows a note, not this row's table.
  lootCleared?: boolean
  onItemClick: (id: number) => void
  wishlistItemIds: Set<number>
  charLevel: number | null
  // liveLevel: the live spawn's actual level (Zeal target descriptors).
  liveLevel?: number
  // distance: live player→target distance, for the caster in-reach markers.
  distance?: number | null
}): React.ReactElement {
  // The live level when Zeal reports it and it fits this row; otherwise the
  // worst case for a range-spawn NPC, mirroring the resist calculator's
  // convention of using the top end of the level range.
  const levelLabel = npcLiveLevelLabel(npc, liveLevel)
  const mobLevel =
    levelLabel === String(liveLevel)
      ? (liveLevel as number)
      : npc.max_level > npc.level
        ? npc.max_level
        : npc.level
  const pbaoe = charLevel != null ? pbaoeReduction(charLevel, mobLevel) : null
  const hidden = useNPCOverlayHiddenItems('dashboard')
  const { tagStyle, sectionOrder, tagOrder } = useNPCOverlayDisplay()
  const vis = (k: string): boolean => !hidden.has(k)
  const anyVis = (...ks: string[]): boolean => ks.some(vis)
  const shownAbilities = sortByTagOrder(
    abilities.filter((a) => a.value !== 0 && vis(abilityKey(a.code))),
    tagOrder,
  )
  // Stats-view sections, rendered in the user's saved order.
  const blocks: Record<NPCSectionId, React.ReactNode> = {
    identity: sections.identity &&
      anyVis('identity.level', 'identity.class', 'identity.race', 'identity.body') && (
      <div>
        <p className="mb-1 text-[9px] font-semibold uppercase tracking-widest" style={{ color: 'var(--color-muted)' }}>Identity</p>
        <div className="flex flex-wrap gap-1.5">
          {vis('identity.level') && (
            <span
              title={
                levelLabel !== npcLevelLabel(npc)
                  ? `Live level from Zeal (DB range ${npcLevelLabel(npc)})`
                  : undefined
              }
            >
              <Stat label="Level" value={levelLabel} color="var(--color-primary)" />
            </span>
          )}
          {vis('identity.class') && <Stat label="Class" value={className(npc.class)} />}
          {vis('identity.race') && <Stat label="Race" value={npc.race_name} />}
          {vis('identity.body') && <Stat label="Body" value={bodyTypeName(npc.body_type)} />}
        </div>
      </div>
    ),
    combat: sections.combat &&
      anyVis('combat.hp', 'combat.mana', 'combat.ac', 'combat.dmg', 'combat.atk', 'combat.speed', 'combat.slowmit', 'combat.pbaoe') && (
      <div>
        <p className="mb-1 text-[9px] font-semibold uppercase tracking-widest" style={{ color: 'var(--color-muted)' }}>Combat</p>
        <div className="flex flex-wrap gap-1.5">
          {vis('combat.hp') && (
            <Stat label="HP" value={npc.hp.toLocaleString()} color="#22c55e" />
          )}
          {vis('combat.mana') && npc.mana > 0 && (
            <Stat label="Mana" value={npc.mana.toLocaleString()} color="#3b82f6" />
          )}
          {vis('combat.ac') && <Stat label="AC" value={npc.ac} />}
          {vis('combat.dmg') && (
            <>
              <Stat label="Min DMG" value={npc.min_dmg} color="#ef4444" />
              <Stat label="Max DMG" value={npc.max_dmg} color="#ef4444" />
            </>
          )}
          {vis('combat.atk') && (
            <Stat label="Atk/Rd" value={npc.attack_count < 0 ? 'default' : npc.attack_count} />
          )}
          {vis('combat.speed') && (
            <Stat label="Speed" value={`${npcRunSpeedPct(npc.run_speed)}%`} />
          )}
          {vis('combat.slowmit') && npc.slow_mitigation > 0 && (
            <Stat label="Slow Mit" value={`${npc.slow_mitigation}%`} color="#f59e0b" />
          )}
        </div>
        {vis('combat.pbaoe') && pbaoe?.applies && (
          <div
            className="mt-1.5 inline-flex w-fit items-center gap-1.5 rounded px-2 py-1"
            style={{ backgroundColor: 'rgba(249,115,22,0.12)' }}
            title={`Project Quarm reduces XP on this kill if more than 50% of the damage was PBAoE (you're level ${charLevel}, mob is ${mobLevel}). Expect ~${Math.round(pbaoe.xpMultiplier * 100)}% of normal XP if you PBAoE it.`}
          >
            <span className="text-[10px] font-semibold uppercase tracking-wider" style={{ color: '#f97316' }}>PBAoE XP</span>
            <span className="text-xs font-semibold tabular-nums" style={{ color: '#f97316' }}>{Math.round(pbaoe.xpMultiplier * 100)}%</span>
          </div>
        )}
      </div>
    ),
    behavior: sections.behavior &&
      ((vis('behavior.delay') && npc.attack_delay > 0) ||
        (vis('behavior.aggro') && npc.aggro_radius > 0) ||
        (vis('behavior.assist') && npc.assist_radius > 0)) && (
      <div>
        <p className="mb-1 text-[9px] font-semibold uppercase tracking-widest" style={{ color: 'var(--color-muted)' }}>Behavior</p>
        <div className="flex flex-wrap gap-1.5">
          {vis('behavior.delay') && npc.attack_delay > 0 && (
            <Stat label="Delay" value={`${(npc.attack_delay / 10).toFixed(1)}s`} />
          )}
          {vis('behavior.aggro') && npc.aggro_radius > 0 && (
            <Stat label="Aggro" value={npc.aggro_radius} />
          )}
          {vis('behavior.assist') && npc.assist_radius > 0 && (
            <Stat label="Assist" value={npc.assist_radius} />
          )}
        </div>
      </div>
    ),
    resists: sections.resists &&
      anyVis('resists.mr', 'resists.cr', 'resists.fr', 'resists.dr', 'resists.pr') && (
      <div>
        <p className="mb-1 text-[9px] font-semibold uppercase tracking-widest" style={{ color: 'var(--color-muted)' }}>Resists</p>
        <div className="flex flex-wrap gap-1.5">
          {vis('resists.mr') && <ResistChip type="magic"   value={npc.mr} />}
          {vis('resists.cr') && <ResistChip type="cold"    value={npc.cr} />}
          {vis('resists.fr') && <ResistChip type="fire"    value={npc.fr} />}
          {vis('resists.dr') && <ResistChip type="disease" value={npc.dr} />}
          {vis('resists.pr') && <ResistChip type="poison"  value={npc.pr} />}
        </div>
      </div>
    ),
    attributes: sections.attributes &&
      anyVis('attributes.str', 'attributes.sta', 'attributes.dex', 'attributes.agi', 'attributes.int', 'attributes.wis', 'attributes.cha') && (
      <div>
        <p className="mb-1 text-[9px] font-semibold uppercase tracking-widest" style={{ color: 'var(--color-muted)' }}>Attributes</p>
        <div className="flex flex-wrap gap-1.5">
          {vis('attributes.str') && <Stat label="STR" value={npc.str} />}
          {vis('attributes.sta') && <Stat label="STA" value={npc.sta} />}
          {vis('attributes.dex') && <Stat label="DEX" value={npc.dex} />}
          {vis('attributes.agi') && <Stat label="AGI" value={npc.agi} />}
          {vis('attributes.int') && <Stat label="INT" value={npc.int} />}
          {vis('attributes.wis') && <Stat label="WIS" value={npc.wis} />}
          {vis('attributes.cha') && <Stat label="CHA" value={npc.cha} />}
        </div>
      </div>
    ),
    special_abilities: sections.special_abilities && shownAbilities.length > 0 && (
      <div>
        <p className="mb-1 text-[9px] font-semibold uppercase tracking-widest" style={{ color: 'var(--color-muted)' }}>Special Abilities</p>
        <div className="flex flex-wrap gap-1">
          {shownAbilities.map((a) => (
            <AbilityBadge key={a.code} ability={a} tagStyle={tagStyle} />
          ))}
        </div>
      </div>
    ),
    spells: casterSummary && (
      <NPCCasterSummarySection
        summary={casterSummary}
        sections={sections}
        distance={distance}
        theme={{
          heading: 'var(--color-muted)',
          muted: 'var(--color-muted)',
          chipBg: 'rgba(255,255,255,0.08)',
          chipText: 'var(--color-foreground)',
        }}
      />
    ),
    faction: sections.faction && <FactionSection npcId={npc.id} />,
  }
  return (
    <div className="flex flex-col gap-2">
      {variantLabel && (
        <div className="flex items-center gap-2 border-b pb-1" style={{ borderColor: 'var(--color-border)' }}>
          <span className="text-[11px] font-bold uppercase tracking-wider" style={{ color: 'var(--color-primary)' }}>
            {variantLabel}
          </span>
        </div>
      )}
      {view === 'loot' ? (
        lootCleared ? (
          <p className="px-1 py-1 text-xs" style={{ color: 'var(--color-muted-foreground)' }}>
            Shadow copy: the encounter script clears its loot, so it drops nothing. Stats match the original.
          </p>
        ) : (
          <LootSection npcId={npc.id} onItemClick={onItemClick} wishlistItemIds={wishlistItemIds} />
        )
      ) : (
        <>
          {sectionOrder.map((id) => (
            <React.Fragment key={id}>{blocks[id]}</React.Fragment>
          ))}
        </>
      )}
    </div>
  )
}

// Exported for the Settings live preview.
export function NPCCard({
  state,
  view,
  sections,
  onItemClick,
  wishlistItemIds,
  charLevel,
  dist,
  onOpenTimers,
}: {
  state: TargetState
  view: View
  sections: NPCOverlaySections
  onItemClick: (id: number) => void
  wishlistItemIds: Set<number>
  charLevel: number | null
  // dist is the live distance feed; null while the target is pinned (the
  // feed always describes the live target, not the pinned one).
  dist: NPCTargetDistance | null
  onOpenTimers?: () => void
}): React.ReactElement {
  const npc = state.npc_data
  const distance = dist?.distance ?? null
  const abilities = state.special_abilities ?? []
  const variants = state.variants ?? []
  // npc is the strongest row (backend headlines it); the disclosure shows the
  // rest. Filter by id rather than slice so the primary never double-renders.
  const otherVariants = npc ? variants.filter((v) => v.npc.id !== npc.id) : []
  const primaryVariant = npc ? variants.find((v) => v.npc.id === npc.id) : undefined
  const primaryLabel =
    npc && primaryVariant && otherVariants.length > 0
      ? `${className(npc.class)} · L${npcLevelLabel(npc)} · ${npc.hp.toLocaleString()} HP${variantSuffix(primaryVariant)}`
      : undefined

  // Timers tab works for any target (player or NPC). Player lookup only runs
  // when there's no DB record — that's the case where the target is a player.
  const targetTimers = useTargetTimers(state.target_name, state.target_id)
  const { player, loading: playerLoading } = useTargetPlayer(state.target_name, !npc)

  const lastUpdated = new Date(state.last_updated).toLocaleTimeString([], {
    hour: '2-digit', minute: '2-digit', second: '2-digit',
  })

  return (
    <div className="flex flex-1 flex-col gap-2 overflow-y-auto p-3">
      <div className="rounded-lg p-3" style={{ backgroundColor: 'var(--color-surface-2)', border: '1px solid var(--color-border)' }}>
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0 flex-1">
            <h2 className="text-base font-bold leading-tight" style={{ color: 'var(--color-foreground)' }}>
              {state.target_name ?? 'Unknown'}
            </h2>
            {state.pet_owner && (
              <p className="mt-0.5 text-[11px] italic" style={{ color: 'var(--color-muted-foreground)' }}>
                Pet of {state.pet_owner}
              </p>
            )}
            {state.current_zone && (
              <p className="mt-0.5 text-[11px]" style={{ color: 'var(--color-muted)' }}>{state.current_zone}</p>
            )}
          </div>
          <span className="shrink-0 text-[10px] tabular-nums" style={{ color: 'var(--color-muted)' }}>{lastUpdated}</span>
        </div>

        {state.is_corpse ? (
          <TargetHPBar percent={0} />
        ) : state.hp_percent >= 0 ? (
          <TargetHPBar percent={state.hp_percent} at={state.hp_at} />
        ) : null}

        {((npc && (npc.raid_target === 1 || npc.rare_spawn === 1)) ||
          (sections.distance && dist?.has_descriptors)) && (
          <div className="mt-1.5 flex flex-wrap items-center gap-1.5">
            {sections.distance && dist && <NPCDistanceChip dist={dist} />}
            {npc?.raid_target === 1 && (
              <span className="rounded px-1.5 py-0.5 text-[10px] font-semibold text-white" style={{ backgroundColor: '#7c3aed' }}>RAID TARGET</span>
            )}
            {npc?.rare_spawn === 1 && (
              <span className="rounded px-1.5 py-0.5 text-[10px] font-semibold text-white" style={{ backgroundColor: '#b45309' }}>RARE SPAWN</span>
            )}
          </div>
        )}

        {view !== 'timers' && sections.debuffs && (
          <TargetDebuffStrip
            targetName={state.target_name}
            targetId={state.target_id}
            onOpen={onOpenTimers}
          />
        )}
      </div>

      {view === 'timers' ? (
        <TargetTimerList
          timers={targetTimers}
          targetName={state.target_name}
          targetId={state.target_id}
        />
      ) : npc ? (
        // The backend orders variants strongest-first, so npc/abilities is the
        // most boss-like row (raid_target, then HP) — headline it, and tuck any
        // remaining same-name rows under a collapsed disclosure so raids aren't
        // buried in duplicate cards.
        <>
          <NPCDetails
            npc={npc}
            abilities={abilities}
            casterSummary={state.caster_summary}
            sections={sections}
            view={view}
            // Label the headline row too once siblings exist, so same-looking
            // rows (A Valiant Spirit) can be told apart.
            variantLabel={primaryLabel}
            onItemClick={onItemClick}
            wishlistItemIds={wishlistItemIds}
            charLevel={charLevel}
            liveLevel={state.live_level}
            distance={distance}
            lootCleared={state.loot_cleared}
          />
          {otherVariants.length > 0 && (
            <OtherVariants
              key={npc.id}
              variants={otherVariants}
              sections={sections}
              view={view}
              onItemClick={onItemClick}
              wishlistItemIds={wishlistItemIds}
              charLevel={charLevel}
              liveLevel={state.live_level}
              distance={distance}
            />
          )}
        </>
      ) : view === 'loot' ? (
        <div className="rounded px-3 py-2 text-xs" style={{ backgroundColor: 'var(--color-surface-2)', color: 'var(--color-muted)' }}>
          No loot — this target isn&rsquo;t an NPC in the database.
        </div>
      ) : (
        <TargetPlayerCard player={player} loading={playerLoading} />
      )}
    </div>
  )
}

export default function NPCPanel({
  defaultX = 660,
  defaultY = 24,
  defaultWidth = 380,
  defaultHeight = 600,
  snapGridSize,
  onLayoutChange,
}: NPCPanelProps): React.ReactElement {
  const [target, setTarget] = useState<TargetState | null>(null)
  const [status, setStatus] = useState<LogTailerStatus | null>(null)
  const [view, setView] = useNPCOverlayView('dashboard')
  const [modalItem, setModalItem] = useState<Item | null>(null)
  const [modalOpen, setModalOpen] = useState(false)
  // Pin holds the displayed target and ignores incoming swaps until unpinned.
  // Ref mirrors state so the WS handler stays stable (no re-subscribe).
  const [pinned, setPinned] = useState(false)
  const pinnedRef = useRef(false)
  const sections = useNPCOverlaySections('dashboard')
  const outlineMatches = useNPCOutlineMatches(target)
  const wishlistItemIds = useWishlistItemIds()
  const charLevel = useActiveCharacterLevel()
  const dist = useNPCTargetDistance()

  useEffect(() => {
    getOverlayNPCTarget().then(setTarget).catch(() => setTarget(null))
    getLogStatus().then(setStatus).catch(() => setStatus(null))
  }, [])

  const handleMessage = useCallback((msg: { type: string; data: unknown }) => {
    if (msg.type !== WSEvent.OverlayNPCTarget) return
    if (pinnedRef.current) return
    setTarget(msg.data as TargetState)
  }, [])

  const togglePin = useCallback(() => {
    setPinned((p) => {
      const next = !p
      pinnedRef.current = next
      // On unpin, snap back to the live target.
      if (!next) getOverlayNPCTarget().then(setTarget).catch(() => {})
      return next
    })
  }, [])

  const wsState = useWebSocket(handleMessage)

  const handleItemClick = useCallback((id: number) => {
    if (!id) return
    getItem(id)
      .then((item) => {
        setModalItem(item)
        setModalOpen(true)
      })
      .catch(() => {
        setModalItem(null)
        setModalOpen(false)
      })
  }, [])

  return (
    <>
      <OverlayWindow
        title={
          <span style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            <Crosshair size={13} style={{ color: 'var(--color-primary)' }} />
            <ViewToggle view={view} onChange={setView} />
          </span>
        }
        headerRight={
          <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            {target?.npc_data && (
              <Link
                to={`/npcs?select=${target.npc_data.id}`}
                title="Open in NPC database"
                style={{ color: 'var(--color-muted)', display: 'flex', alignItems: 'center' }}
              >
                <Database size={12} />
              </Link>
            )}
            {target?.npc_data && <CopyTargetStatsButton state={target} />}
            {(target?.has_target || pinned) && (
              <TargetPinButton pinned={pinned} onToggle={togglePin} />
            )}
            {window.electron?.overlay && (
              <button
                onClick={() => window.electron.overlay.toggleNPC()}
                title="Pop out NPC overlay as floating window"
                style={{ background: 'none', border: 'none', cursor: 'pointer', padding: '1px 3px', color: 'var(--color-muted)', display: 'flex', alignItems: 'center' }}
              >
                <ExternalLink size={12} />
              </button>
            )}
            <ConnPill state={wsState} status={status} />
          </div>
        }
        // A matched outline rule draws its own frame (with the pin ring
        // inside it); otherwise the pin keeps the plain gold outline.
        outlineColor={pinned && outlineMatches.length === 0 ? '#c9a84c' : undefined}
        frame={<NPCOutlineFrame rule={outlineMatches[0]} pinned={pinned} />}
        defaultWidth={defaultWidth}
        defaultHeight={defaultHeight}
        defaultX={defaultX}
        defaultY={defaultY}
        minWidth={260}
        minHeight={200}
        snapGridSize={snapGridSize}
        onLayoutChange={onLayoutChange}
      >
        <StatusBar status={status} />
        {target?.has_target && <NPCOutlineLabels rules={outlineMatches} />}
        {target === null ? (
          <div className="flex flex-1 items-center justify-center">
            <p className="text-sm" style={{ color: 'var(--color-muted)' }}>Loading…</p>
          </div>
        ) : target.has_target ? (
          <ZealStaleFrame at={pinned ? undefined : target.target_at}>
            <NPCCard state={target} view={view} sections={sections} onItemClick={handleItemClick} wishlistItemIds={wishlistItemIds} charLevel={charLevel} dist={pinned ? null : dist} onOpenTimers={() => setView('timers')} />
          </ZealStaleFrame>
        ) : (
          <NoTarget zone={target.current_zone} />
        )}
      </OverlayWindow>
      <ItemDetailModal item={modalItem} open={modalOpen} onClose={() => setModalOpen(false)} />
    </>
  )
}
