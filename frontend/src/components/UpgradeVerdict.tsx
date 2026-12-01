/**
 * UpgradeVerdict — one line under an item's name on the Items page and the
 * item modal: "Upgrade for Osui: +90 · Range", "Not an upgrade for Osui", and
 * a wanted-focus note when the item carries one of the character's picked
 * foci. It only gives a verdict once scoring has succeeded for this item, so
 * loading, a backend error or a stale result never reads as "not an upgrade".
 */
import React from 'react'
import { upgradeKey, useUpgradeInfo } from '../hooks/useUpgradeScores'

export default function UpgradeVerdict({ itemId }: { itemId: number }): React.ReactElement | null {
  const info = useUpgradeInfo([itemId])
  if (info.status !== 'ready' || info.key !== upgradeKey([itemId])) return null
  const upgrade = info.scores.get(itemId)
  const wanted = info.priority.get(itemId)
  const who = info.character
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-xs" title="Gear Upgrade Finder score, using its saved weights">
      {upgrade ? (
        <span className="font-semibold" style={{ color: '#4ade80' }}>
          ▲ Upgrade for {who}: +{upgrade.score.toFixed(0)} · {upgrade.slot_label}
        </span>
      ) : (
        <span style={{ color: 'var(--color-muted)' }}>Not an upgrade for {who}</span>
      )}
      {wanted && (
        <span className="font-semibold" style={{ color: '#eab308' }}>
          Wanted focus: {wanted.focus_name} (stats {wanted.score >= 0 ? '+' : ''}
          {wanted.score.toFixed(0)}, {wanted.slot_label})
        </span>
      )}
    </div>
  )
}
