/**
 * UpgradeBadge — the green "▲ +90 Range" pill marking an item as a Gear
 * Upgrade Finder upgrade for the active character. Used on loot rows (NPC
 * overlay, NPC panel, NPC database), item search results and item pages.
 * `compact` drops the slot label for tight rows.
 */
import React from 'react'
import type { ItemUpgradeScore } from '../services/api'

export default function UpgradeBadge({
  upgrade,
  character,
  title,
  compact,
}: {
  upgrade: ItemUpgradeScore
  character?: string
  title?: string
  compact?: boolean
}): React.ReactElement {
  const who = character || 'your active character'
  return (
    <span
      title={title ?? `Gear upgrade for ${who} (${upgrade.slot_label})`}
      style={{
        display: 'inline-flex',
        alignItems: 'center',
        gap: 3,
        flexShrink: 0,
        padding: '0 5px',
        borderRadius: 4,
        fontSize: 10,
        lineHeight: '15px',
        fontWeight: 700,
        color: '#4ade80',
        backgroundColor: 'rgba(34,197,94,0.16)',
        border: '1px solid rgba(34,197,94,0.45)',
        fontVariantNumeric: 'tabular-nums',
        whiteSpace: 'nowrap',
      }}
    >
      ▲ +{upgrade.score.toFixed(0)}
      {!compact && upgrade.slot_label && (
        <span style={{ fontWeight: 500, opacity: 0.85 }}>{upgrade.slot_label}</span>
      )}
    </span>
  )
}
