/**
 * Raid composition from a roster: per-class counts, unclassed members and the
 * classes nobody covers. Shared by the Raid Summary page, the Raid Readiness
 * overlay's summary mode and its dashboard panel.
 */
import type { ClassCode, RaidRosterMember, RaidRosterSnapshot } from '../types/raid'

// Canonical EQ class order (Zeal's 1-indexed class ids, the class select on
// every character page), so the class grid and the missing list always read
// in the same order.
export const CLASS_ORDER: ClassCode[] = [
  'war', 'clr', 'pal', 'rng', 'sk', 'dru', 'mnk', 'brd', 'rog', 'shm', 'nec', 'wiz', 'mag', 'enc', 'bst',
]

// Roles a raid can't function without at all — flagged more prominently than
// a merely-absent utility class.
export const CRITICAL_CLASSES = new Set<ClassCode>(['war', 'clr', 'shm', 'enc'])

export const CLASS_ABBR: Record<ClassCode, string> = {
  war: 'WAR', clr: 'CLR', pal: 'PAL', rng: 'RNG', sk: 'SHD', dru: 'DRU', mnk: 'MNK', brd: 'BRD',
  rog: 'ROG', shm: 'SHM', nec: 'NEC', wiz: 'WIZ', mag: 'MAG', enc: 'ENC', bst: 'BST',
}

export const CLASS_FULL: Record<ClassCode, string> = {
  war: 'Warrior', clr: 'Cleric', pal: 'Paladin', rng: 'Ranger', sk: 'Shadow Knight', dru: 'Druid',
  mnk: 'Monk', brd: 'Bard', rog: 'Rogue', shm: 'Shaman', nec: 'Necromancer', wiz: 'Wizard',
  mag: 'Magician', enc: 'Enchanter', bst: 'Beastlord',
}

export interface RaidComposition {
  total: number
  counts: Map<ClassCode, number>
  unclassedCount: number
  // Every class with nobody in it, in class order. An empty raid is
  // trivially missing everything; callers gate warnings on the roster status.
  missing: ClassCode[]
  missingCritical: ClassCode[]
  missingOther: ClassCode[]
}

export function summarizeRaid(members: RaidRosterMember[]): RaidComposition {
  const counts = new Map<ClassCode, number>()
  let unclassedCount = 0
  for (const m of members) {
    const code = m.code as ClassCode | undefined
    if (!code) {
      unclassedCount++
      continue
    }
    counts.set(code, (counts.get(code) ?? 0) + 1)
  }
  const missing = CLASS_ORDER.filter((c) => (counts.get(c) ?? 0) === 0)
  return {
    total: members.length,
    counts,
    unclassedCount,
    missing,
    missingCritical: missing.filter((c) => CRITICAL_CLASSES.has(c)),
    missingOther: missing.filter((c) => !CRITICAL_CLASSES.has(c)),
  }
}

// Where the live roster stands. Only 'in-raid' may show missing classes or
// red warnings: a disconnected pipe or a solo player isn't "missing" anyone.
export type RaidRosterStatus = 'loading' | 'disconnected' | 'not-in-raid' | 'in-raid'

export function raidRosterStatus(roster: RaidRosterSnapshot | null): RaidRosterStatus {
  if (!roster) return 'loading'
  if (!roster.zeal_connected) return 'disconnected'
  if (!roster.in_raid || roster.members.length === 0) return 'not-in-raid'
  return 'in-raid'
}

export const RAID_STATUS_TEXT: Record<Exclude<RaidRosterStatus, 'in-raid'>, string> = {
  loading: 'Loading roster…',
  disconnected: 'Waiting for Zeal',
  'not-in-raid': 'Not in a raid',
}

// One line for a collapsed overlay: "42 · Missing: Bard, Beastlord",
// "42 · All classes", or the neutral status text.
export function raidSummaryLine(status: RaidRosterStatus, comp: RaidComposition): string {
  if (status !== 'in-raid') return RAID_STATUS_TEXT[status]
  if (comp.missing.length === 0) return `${comp.total} · All classes`
  return `${comp.total} · Missing: ${comp.missing.map((c) => CLASS_FULL[c]).join(', ')}`
}
