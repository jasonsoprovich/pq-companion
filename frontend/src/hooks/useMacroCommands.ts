import { useEffect, useState } from 'react'
import { getMacroCommands } from '../services/api'
import type { MacroCommands } from '../types/zeal'

// useMacroCommands loads what the command builder can offer for a character.
// data is null while loading, on error, or with no character.
export function useMacroCommands(character: string): {
  data: MacroCommands | null
  error: string | null
} {
  const [state, setState] = useState<{ data: MacroCommands | null; error: string | null }>({
    data: null,
    error: null,
  })
  useEffect(() => {
    setState({ data: null, error: null })
    if (!character) return
    let cancelled = false
    getMacroCommands(character)
      .then((data) => { if (!cancelled) setState({ data, error: null }) })
      .catch((err: Error) => { if (!cancelled) setState({ data: null, error: err.message }) })
    return () => { cancelled = true }
  }, [character])
  return state
}
