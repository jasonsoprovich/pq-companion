/**
 * RaidSummaryBody — the Raid Readiness overlay's summary mode: how many are
 * in the raid, a count per class, and the classes nobody covers (warrior,
 * cleric, shaman and enchanter in red). Shared by the popout and the
 * dashboard panel; `variant` picks the colors for a transparent overlay or a
 * themed panel. Shows neutral text instead of warnings until the player is
 * actually in a raid.
 */
import React from 'react'
import { Users } from 'lucide-react'
import {
  CLASS_ABBR,
  CLASS_FULL,
  CLASS_ORDER,
  CRITICAL_CLASSES,
  RAID_STATUS_TEXT,
  type RaidComposition,
  type RaidRosterStatus,
} from '../../lib/raidComposition'
import { classColor } from '../../lib/raidColors'
import { useDPSClassColors } from '../../hooks/useDPSClassColors'

const RED = '#ef4444'

export default function RaidSummaryBody({
  status,
  comp,
  variant,
}: {
  status: RaidRosterStatus
  comp: RaidComposition
  variant: 'window' | 'panel'
}): React.ReactElement {
  const win = variant === 'window'
  const fg = win ? 'rgba(255,255,255,0.9)' : 'var(--color-foreground)'
  const muted = win ? 'rgba(255,255,255,0.4)' : 'var(--color-muted)'
  const cellBg = win ? 'rgba(255,255,255,0.05)' : 'var(--color-surface-2)'
  // Class colors match the DPS meter's (Settings → DPS Class Colors).
  const palette = useDPSClassColors()

  if (status !== 'in-raid') {
    return (
      <div style={{ flex: 1, display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', gap: 6, padding: 16, color: muted }}>
        <Users size={22} style={{ opacity: 0.25 }} />
        <p style={{ fontSize: 11, margin: 0, textAlign: 'center' }}>{RAID_STATUS_TEXT[status]}</p>
      </div>
    )
  }

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 8, padding: '8px 10px' }}>
      <div style={{ display: 'flex', alignItems: 'baseline', gap: 6 }}>
        <span style={{ fontSize: 18, fontWeight: 700, color: fg, fontVariantNumeric: 'tabular-nums' }}>{comp.total}</span>
        <span style={{ fontSize: 11, color: muted }}>in raid</span>
        {comp.unclassedCount > 0 && (
          <span style={{ fontSize: 10, color: muted, marginLeft: 'auto' }}>Unknown: {comp.unclassedCount}</span>
        )}
      </div>
      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(58px, 1fr))', gap: 4 }}>
        {CLASS_ORDER.map((c, i) => {
          const n = comp.counts.get(c) ?? 0
          const missingCritical = n === 0 && CRITICAL_CLASSES.has(c)
          // CLASS_ORDER follows the game's class ids (warrior = 1).
          const cc = classColor(palette, i + 1)
          return (
            <div
              key={c}
              title={`${CLASS_FULL[c]}: ${n}`}
              style={{
                display: 'flex', justifyContent: 'space-between', alignItems: 'center',
                padding: '2px 6px', borderRadius: 4, fontSize: 11,
                backgroundColor: missingCritical ? 'rgba(220,38,38,0.15)' : cellBg,
                border: `1px solid ${missingCritical ? RED : 'transparent'}`,
                borderLeft: `3px solid ${missingCritical ? RED : cc}`,
                opacity: n === 0 && !missingCritical ? 0.45 : 1,
              }}
            >
              <span style={{ color: missingCritical ? RED : cc, fontWeight: 600 }}>{CLASS_ABBR[c]}</span>
              <span style={{ color: missingCritical ? RED : fg, fontWeight: 700, fontVariantNumeric: 'tabular-nums' }}>{n}</span>
            </div>
          )
        })}
      </div>
      {comp.missing.length === 0 ? (
        <p style={{ fontSize: 11, margin: 0, color: '#22c55e' }}>Every class is covered.</p>
      ) : (
        <p style={{ fontSize: 11, margin: 0, color: muted, lineHeight: 1.5 }}>
          Missing:{' '}
          {comp.missingCritical.map((c, i) => (
            <span key={c} style={{ color: RED, fontWeight: 600 }}>
              {CLASS_FULL[c]}{i < comp.missingCritical.length - 1 || comp.missingOther.length > 0 ? ', ' : ''}
            </span>
          ))}
          <span style={{ color: fg }}>{comp.missingOther.map((c) => CLASS_FULL[c]).join(', ')}</span>
        </p>
      )}
    </div>
  )
}
