/**
 * alertGate — some system alerts (built-in kill counters) only belong to
 * people using their overlay. The backend marks those with
 * requires_overlay; this checks that the overlay is open (as its own
 * popout or a stack tab) before the alert shows or speaks.
 */
import type { TriggerFired } from '../types/trigger'

export async function alertAllowed(fired: TriggerFired): Promise<boolean> {
  const key = fired.requires_overlay
  if (!key) return true
  const states = window.electron?.overlay?.popoutWindowStates
  // Outside Electron there are no overlays to check; let it through.
  if (!states) return true
  try {
    return (await states())[key] === 'open'
  } catch {
    return false
  }
}
