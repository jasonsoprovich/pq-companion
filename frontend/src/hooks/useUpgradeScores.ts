import { useCallback, useEffect, useState } from 'react'
import {
  getCharacterItemUpgradeScores,
  listCharacters,
  type ItemPriorityFocus,
  type ItemUpgradeScore,
} from '../services/api'
import { useWebSocket, type WsMessage } from './useWebSocket'
import { WSEvent } from '../lib/wsEvents'

// idle = no item ids or no active character; a verdict ("not an upgrade") is
// only safe to show once status is 'ready' for the ids asked about.
export type UpgradeStatus = 'idle' | 'loading' | 'ready' | 'error'

export interface UpgradeInfo {
  // Upgrades only (score > 0).
  scores: Map<number, ItemUpgradeScore>
  // Items carrying one of the character's wanted foci, whatever their score.
  priority: Map<number, ItemPriorityFocus>
  status: UpgradeStatus
  // The active character the scores were computed for ('' until resolved).
  character: string
  // The sorted id key this result belongs to, so a caller never reads a
  // previous item's result as the current one's verdict.
  key: string
}

/**
 * Returns the Gear Upgrade Finder score for each of itemIds that would be an
 * upgrade for the active character (score > 0), keyed by item id. Items that
 * aren't upgrades — or can't be worn — are simply absent. Like
 * useActiveCharacterLevel it resolves the active character itself, so it
 * works in standalone overlay windows, and refetches on character switch or
 * config updates (a fresh Zeal export changes what's equipped).
 */
export function useUpgradeScores(itemIds: number[]): Map<number, ItemUpgradeScore> {
  return useUpgradeInfo(itemIds).scores
}

/**
 * useUpgradeScores plus the wanted-focus flags: priority lists items carrying
 * a focus the character picked in the finder, even when they're a stat loss.
 */
export function useUpgradeInfo(itemIds: number[]): UpgradeInfo {
  const [info, setInfo] = useState<UpgradeInfo>(EMPTY)
  const [rev, setRev] = useState(0)
  const key = upgradeKey(itemIds)

  useEffect(() => {
    if (!key) {
      setInfo(EMPTY)
      return
    }
    setInfo({ ...EMPTY, status: 'loading', key })
    let cancelled = false
    listCharacters()
      .then(async (resp) => {
        const active = resp.active?.toLowerCase()
        const char = resp.characters.find((c) => c.name.toLowerCase() === active)
        if (!char) {
          if (!cancelled) setInfo({ ...EMPTY, key })
          return
        }
        const r = await getCharacterItemUpgradeScores(char.id, key.split(',').map(Number))
        if (cancelled) return
        const byId = <T,>(rec: Record<string, T> | undefined): Map<number, T> =>
          new Map(Object.entries(rec ?? {}).map(([id, v]) => [Number(id), v]))
        setInfo({
          scores: byId(r.scores),
          priority: byId(r.priority),
          status: 'ready',
          character: char.name,
          key,
        })
      })
      .catch(() => {
        if (!cancelled) setInfo({ ...EMPTY, status: 'error', key })
      })
    return () => {
      cancelled = true
    }
  }, [key, rev])

  const handle = useCallback((msg: WsMessage) => {
    if (msg.type === WSEvent.ConfigCharacterDetected || msg.type === WSEvent.ConfigUpdated) {
      setRev((n) => n + 1)
    }
  }, [])
  useWebSocket(handle)

  return info
}

const EMPTY: UpgradeInfo = {
  scores: new Map(),
  priority: new Map(),
  status: 'idle',
  character: '',
  key: '',
}

export function upgradeKey(itemIds: number[]): string {
  return [...new Set(itemIds)].sort((a, b) => a - b).join(',')
}
