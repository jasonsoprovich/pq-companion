import { useCallback, useEffect, useState } from 'react'
import { getConfig } from '../services/api'
import { useWebSocket, type WsMessage } from './useWebSocket'
import { WSEvent } from '../lib/wsEvents'

export type RaidReadinessMode = 'summary' | 'encounter'

/**
 * What the Raid Readiness overlay and dashboard panel show
 * (preferences.raid_readiness_mode): the raid composition summary (default)
 * or the encounter MIN-role check. Refreshed on `config:updated`.
 */
export function useRaidReadinessMode(): RaidReadinessMode {
  const [mode, setMode] = useState<RaidReadinessMode>('summary')
  const load = useCallback(() => {
    getConfig()
      .then((c) => setMode(c.preferences?.raid_readiness_mode === 'encounter' ? 'encounter' : 'summary'))
      .catch(() => {})
  }, [])
  useEffect(() => { load() }, [load])
  useWebSocket(useCallback((msg: WsMessage) => {
    if (msg.type === WSEvent.ConfigUpdated) load()
  }, [load]))
  return mode
}
