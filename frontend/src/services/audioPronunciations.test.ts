import { beforeEach, describe, expect, it, vi } from 'vitest'

// speakTextForTest's phonetic-transform handling, with Web Speech stubbed so
// the spoken text can be captured. No DOM: the stubs are minimal globals.
vi.mock('./api', () => ({
  piperSynthesize: vi.fn(),
  kokoroSynthesize: vi.fn(),
  sapiSynthesize: vi.fn(),
}))

const spoken: string[] = []

class FakeUtterance {
  text: string
  volume = 1
  rate = 1
  voice: unknown = null
  constructor(text: string) { this.text = text }
  addEventListener(): void {}
  removeEventListener(): void {}
}

beforeEach(() => {
  spoken.length = 0
  const g = globalThis as Record<string, unknown>
  g.SpeechSynthesisUtterance = FakeUtterance
  g.window = {
    speechSynthesis: {
      speak: (u: FakeUtterance) => spoken.push(u.text),
      cancel: () => {},
      getVoices: () => [],
      addEventListener: () => {},
    },
  }
})

describe('speakTextForTest pronunciations', async () => {
  const audio = await import('./audio')
  const list = [
    { text: 'A', spoken: 'B', enabled: true },
    { text: 'B', spoken: 'C', enabled: true },
  ]

  it('applies the saved list like a real fire', () => {
    audio.setTTSPronunciations(list)
    audio.speakTextForTest('A is up')
    expect(spoken).toEqual(['B is up'])
  })

  it('speaks literally with an empty override (row preview)', () => {
    audio.setTTSPronunciations(list)
    audio.speakTextForTest('B', '', 1, undefined, undefined, [])
    expect(spoken).toEqual(['B'])
  })

  it('previews an unsaved draft list', () => {
    audio.setTTSPronunciations([])
    audio.speakTextForTest('A', '', 1, undefined, undefined, list)
    expect(spoken).toEqual(['B'])
  })

  it('calls onEnd without speaking when the result is blank', () => {
    const onEnd = vi.fn()
    audio.speakTextForTest('a', '', 1, onEnd, undefined, [{ text: 'a', spoken: '', enabled: true }])
    expect(spoken).toEqual([])
    expect(onEnd).toHaveBeenCalledOnce()
  })
})
