import { describe, expect, it } from 'vitest'
import type { ChatLine, ChatTabDef, ChatWindowDef } from '../types/chatWindow'
import { presetDef } from './chatWindow'
import {
  MAX_TABS,
  MORE_TAB,
  afterConvClose,
  applyAppend,
  baseTabs,
  convTabs,
  customTabs,
  lineInTab,
  materializeTabs,
  moreTabPossible,
  muteTab,
  resolveActive,
  selectTab,
  shownUnread,
  sourceOffered,
  tabLineCounts,
  tabsOffered,
  tellParents,
  type ChatTab,
  type Convs,
  type Counts,
  type UnreadCtx,
} from './chatTabs'

let seq = 0
function line(channel: string, extra: Partial<ChatLine> = {}): ChatLine {
  seq++
  return { seq, ts: seq, channel, text: '', ...extra }
}
const guild = (): ChatLine => line('guild', { speaker: 'Bob' })
const say = (): ChatLine => line('say', { speaker: 'Bob' })
const tell = (peer: string): ChatLine => line('tell', { speaker: peer, peer })
const combat = (): ChatLine => line('other', { kind: 'combat' })
const system = (): ChatLine => line('other', { kind: 'system' })

function win(sources: Partial<ChatWindowDef['sources']>, appearance: Partial<ChatWindowDef['appearance']> = {}): ChatWindowDef {
  const d = presetDef('blank')
  return {
    ...d,
    sources: { channels: [], ...sources },
    appearance: { ...d.appearance, layout: 'tabs', ...appearance },
  }
}

function tab(id: string, name: string, sources: string[], quiet = false): ChatTabDef {
  return { id, name, sources, ...(quiet ? { quiet } : {}) }
}

// Social (say, guild, tell, system), Guild, Combat (quiet).
const social = win(
  { channels: ['say', 'guild', 'tell'], other: true },
  {
    tabs: [
      tab('social', 'Social', ['say', 'guild', 'tell', 'other:system']),
      tab('guild', 'Guild', ['guild']),
      tab('combat', 'Combat', ['other:combat', 'other:spells'], true),
    ],
  },
)

function ctx(tabs: ChatTab[], active: string, extra: Partial<UnreadCtx> = {}): UnreadCtx {
  return { tabs, active, tellTabs: false, convQuiet: () => false, ...extra }
}

describe('membership', () => {
  const tabs = customTabs(social, [guild()])
  const [s, g, c] = tabs

  it('puts a line in every tab that holds one of its sources', () => {
    const l = guild()
    expect(lineInTab(s, l, tabs)).toBe(true)
    expect(lineInTab(g, l, tabs)).toBe(true)
    expect(lineInTab(c, l, tabs)).toBe(false)
  })

  it('matches other lines by kind', () => {
    expect(lineInTab(s, system(), tabs)).toBe(true)
    expect(lineInTab(c, combat(), tabs)).toBe(true)
    expect(lineInTab(s, combat(), tabs)).toBe(false)
  })

  it('adds a More tab only for lines in no custom tab', () => {
    expect(customTabs(social, [guild(), combat()]).some((t) => t.id === MORE_TAB)).toBe(false)
    const loot = line('other', { kind: 'loot' })
    const withMore = customTabs(social, [guild(), loot])
    const more = withMore.find((t) => t.id === MORE_TAB)!
    expect(more).toBeTruthy()
    expect(lineInTab(more, loot, withMore)).toBe(true)
    expect(lineInTab(more, guild(), withMore)).toBe(false)
  })

  it('takes named:* as any named channel', () => {
    const d = win({ all_named: true }, { tabs: [tab('n', 'Named', ['named:*'])] })
    const [n] = customTabs(d, [])
    expect(lineInTab(n, line('general'), [n])).toBe(true)
    expect(lineInTab(n, guild(), [n])).toBe(false)
    expect(lineInTab(n, combat(), [n])).toBe(false)
  })

  it('counts lines per tab', () => {
    const lines = [guild(), say(), combat()]
    expect(tabLineCounts(tabs, lines)).toEqual({ 't:social': 2, 't:guild': 1, 't:combat': 1 })
  })
})

describe('unread', () => {
  const lines = [guild(), say()]
  const tabs = baseTabs(social, lines)

  it('does not count a line you can see, anywhere', () => {
    // Guild lands in Social (active) and Guild: read in Social, so Guild
    // doesn't light up later.
    const c = applyAppend({}, [guild()], ctx(tabs, 't:social'))
    expect(c).toEqual({})
  })

  it('counts every unmuted tab a hidden line is in', () => {
    const c = applyAppend({}, [guild(), combat()], ctx(tabs, 't:combat'))
    // Combat is active, so the combat line counts nowhere; guild counts
    // in Social and Guild.
    expect(c).toEqual({ 't:social': 1, 't:guild': 1 })
  })

  it('never counts toward a muted tab and never your own lines', () => {
    const c = applyAppend({}, [combat(), line('guild', { direction: 'out' })], ctx(tabs, 't:guild'))
    expect(c).toEqual({})
  })

  it('zeroes only the selected tab', () => {
    const c = selectTab({ 't:social': 2, 't:guild': 1 }, 't:guild', { tabs, tellTabs: false })
    expect(c).toEqual({ 't:social': 2, 't:guild': 0 })
  })

  it('muting zeroes an existing count, and a muted tab shows nothing', () => {
    const counts: Counts = { 't:guild': 3 }
    expect(muteTab(counts, 't:guild')).toEqual({ 't:guild': 0 })
    const muted = tabs.map((t) => (t.id === 't:guild' ? { ...t, quiet: true } : t))
    const lc = tabLineCounts(muted, [guild(), guild(), guild()])
    expect(shownUnread('t:guild', counts, { tabs: muted, tellTabs: false }, lc)).toBe(0)
  })

  it('caps a count at the lines its tab holds', () => {
    const lc = tabLineCounts(tabs, [guild()])
    expect(shownUnread('t:guild', { 't:guild': 5 }, { tabs, tellTabs: false }, lc)).toBe(1)
  })

  it('lets More notify, and mute', () => {
    const loot = line('other', { kind: 'loot' })
    const withMore = baseTabs(social, [guild(), loot])
    expect(applyAppend({}, [loot], ctx(withMore, 't:social'))).toEqual({ more: 1 })
    const quietMore = baseTabs({ ...social, appearance: { ...social.appearance, more_quiet: true } }, [loot])
    expect(applyAppend({}, [loot], ctx(quietMore, 't:social'))).toEqual({})
  })
})

describe('tells contract', () => {
  const tellWin = { ...social, appearance: { ...social.appearance, tell_tabs: true } }
  const convs: Convs = {
    ann: { name: 'Ann', open: true, last: 1 },
    kay: { name: 'Kay', open: true, last: 2, quiet: true },
  }
  const tabs = [...baseTabs(tellWin, []), ...convTabs(tellWin, convs)]
  const tctx = (active: string): UnreadCtx =>
    ctx(tabs, active, { tellTabs: true, convQuiet: (p) => !!convs[p]?.quiet })

  it('finds the parents: custom tabs holding tells', () => {
    expect(tellParents(tabs).map((t) => t.id)).toEqual(['t:social'])
  })

  it('counts a tell only toward its conversation', () => {
    expect(applyAppend({}, [tell('ann')], tctx('t:guild'))).toEqual({ 'tell:ann': 1 })
  })

  it('does not count a muted conversation', () => {
    expect(applyAppend({}, [tell('kay')], tctx('t:guild'))).toEqual({})
  })

  it('does not count a tell visible in a parent or its conversation', () => {
    expect(applyAppend({}, [tell('ann')], tctx('t:social'))).toEqual({})
    expect(applyAppend({}, [tell('ann')], tctx('tell:ann'))).toEqual({})
  })

  it('shows conversation counts on the parent, once each', () => {
    const lines = [tell('ann'), tell('ann'), guild()]
    const lc = tabLineCounts(tabs, lines)
    const counts: Counts = { 'tell:ann': 2, 't:social': 1 }
    expect(shownUnread('t:social', counts, { tabs, tellTabs: true }, lc)).toBe(3)
    expect(shownUnread('tell:ann', counts, { tabs, tellTabs: true }, lc)).toBe(2)
  })

  it('selecting a parent reads every conversation', () => {
    const c = selectTab({ 'tell:ann': 2, 't:guild': 1 }, 't:social', { tabs, tellTabs: true })
    expect(c).toEqual({ 'tell:ann': 0, 't:guild': 1, 't:social': 0 })
  })

  it('a muted parent shows nothing, its conversations still do', () => {
    const quiet = tabs.map((t) => (t.id === 't:social' ? { ...t, quiet: true } : t))
    const lc = tabLineCounts(quiet, [tell('ann')])
    const counts: Counts = { 'tell:ann': 1 }
    expect(shownUnread('t:social', counts, { tabs: quiet, tellTabs: true }, lc)).toBe(0)
    expect(shownUnread('tell:ann', counts, { tabs: quiet, tellTabs: true }, lc)).toBe(1)
  })

  it('closing a conversation goes to its parent, else the first tab', () => {
    expect(afterConvClose(tabs)).toBe('t:social')
    const noParent = win({ channels: ['guild', 'tell'] }, { tell_tabs: true, tabs: [tab('g', 'Guild', ['guild'])] })
    const npTabs = baseTabs(noParent, [guild()])
    expect(afterConvClose(npTabs)).toBe('t:g')
  })

  it('treats More as the parent when no tab holds tells, and an active More sees tells', () => {
    const noParent = win({ channels: ['guild', 'tell'] }, { tell_tabs: true, tabs: [tab('g', 'Guild', ['guild'])] })
    const t = tell('ann')
    const npTabs = [...baseTabs(noParent, [t]), ...convTabs(noParent, { ann: { name: 'Ann', open: true, last: 1 } })]
    expect(tellParents(npTabs).map((x) => x.id)).toEqual([MORE_TAB])
    const c = applyAppend({}, [tell('ann')], ctx(npTabs, MORE_TAB, { tellTabs: true }))
    expect(c).toEqual({})
  })
})

describe('automatic tabs', () => {
  it('keeps one tab per source and one count per line', () => {
    const d = win({ channels: ['guild', 'say'], other: true })
    const tabs = baseTabs(d, [])
    expect(tabs.map((t) => t.id)).toEqual(['ch:guild', 'ch:say', 'ch:other'])
    expect(applyAppend({}, [guild(), combat()], ctx(tabs, 'ch:say'))).toEqual({ 'ch:guild': 1, 'ch:other': 1 })
  })

  it('keeps the Tells tab as the parent', () => {
    const d = win({ channels: ['guild', 'tell'] }, { tell_tabs: true })
    expect(tellParents(baseTabs(d, [])).map((t) => t.id)).toEqual(['ch:tell'])
  })
})

describe('materializeTabs', () => {
  it('makes one tab per automatic tab, Other last', () => {
    const d = win({ channels: ['guild', 'tell', 'general'], other: true })
    const tabs = materializeTabs(d, [])
    expect(tabs.map((t) => t.sources)).toEqual([['tell'], ['guild'], ['general'], ['other']])
    expect(tabs.map((t) => t.name)).toEqual(['Tells', 'Guild', 'General', 'Other'])
  })

  it('stays within the tab limit, grouping the rest, and covers every source', () => {
    const named = Array.from({ length: 40 }, (_, i) => `chan${i}`)
    const d = win({ channels: ['guild', 'say', ...named], other: true })
    const tabs = materializeTabs(d, [])
    expect(tabs.length).toBe(MAX_TABS)
    const covered = new Set(tabs.flatMap((t) => t.sources))
    for (const c of ['guild', 'say', 'other', ...named]) expect(covered.has(c)).toBe(true)
    expect(tabs.find((t) => t.name === 'Channels')!.sources.length).toBe(40 - (MAX_TABS - 1 - 3))
  })

  it('gives discovered named channels their own tabs', () => {
    const d = win({ channels: ['guild'], all_named: true })
    const tabs = materializeTabs(d, [line('general'), line('lfg')])
    expect(tabs.map((t) => t.sources[0])).toEqual(['guild', 'general', 'lfg'])
  })

  it('keeps your place when the automatic tabs become custom ones', () => {
    const d = win({ channels: ['guild', 'say'] })
    const custom = { ...d, appearance: { ...d.appearance, tabs: materializeTabs(d, []) } }
    const tabs = baseTabs(custom, [])
    expect(resolveActive('ch:say', tabs)).toBe(tabs[1].id)
    expect(resolveActive('gone', tabs)).toBe(tabs[0].id)
  })
})

describe('tabsOffered', () => {
  it('offers tabs for other lines alone when two kinds are picked', () => {
    expect(tabsOffered(win({ other: true }))).toBe(true)
    expect(tabsOffered(win({ other: true, other_kinds: ['system', 'combat'] }))).toBe(true)
    expect(tabsOffered(win({ other: true, other_kinds: ['system'] }))).toBe(false)
  })

  it('keeps the tells-only case', () => {
    expect(tabsOffered(win({ channels: ['tell'] }))).toBe(true)
    expect(tabsOffered(win({ channels: ['guild'] }))).toBe(false)
  })

  it('always offers tabs to a window with custom tabs', () => {
    expect(tabsOffered(win({ channels: ['guild'] }, { tabs: [tab('g', 'Guild', ['guild'])] }))).toBe(true)
  })
})

describe('sourceOffered', () => {
  it('knows which tab sources the window still takes', () => {
    const d = win({ channels: ['guild'], other: true, other_kinds: ['system'] })
    expect(sourceOffered(d, 'guild')).toBe(true)
    expect(sourceOffered(d, 'say')).toBe(false)
    expect(sourceOffered(d, 'other:system')).toBe(true)
    expect(sourceOffered(d, 'other:combat')).toBe(false)
    expect(sourceOffered(d, 'named:*')).toBe(false)
  })
})

describe('All chat in tabs preset', () => {
  it('only uses sources the window takes, and offers tabs', () => {
    const d = presetDef('everything')
    for (const t of d.appearance.tabs ?? []) {
      for (const s of t.sources) expect(sourceOffered(d, s)).toBe(true)
    }
    expect(tabsOffered(d)).toBe(true)
    const tabs = baseTabs(d, [guild(), combat(), line('general')])
    expect(tabs.map((t) => t.label)).toEqual(['Social', 'Guild', 'Channels', 'Combat'])
  })
})

describe('moreTabPossible', () => {
  it('is false when an Other tab takes every leftover kind', () => {
    const d = win({ channels: ['guild', 'shout'], other: true })
    expect(moreTabPossible(d, [tab('g', 'G', ['guild']), tab('s', 'S', ['shout']), tab('o', 'O', ['other'])])).toBe(false)
  })
  it('is true when a source or kind has no tab', () => {
    expect(moreTabPossible(social, social.appearance.tabs!)).toBe(true) // loot, misc
    const d = win({ channels: ['guild', 'auction'] })
    expect(moreTabPossible(d, [tab('g', 'G', ['guild'])])).toBe(true)
  })
  it('counts named:* for named channels and all_named', () => {
    const d = win({ channels: ['general'], all_named: true })
    expect(moreTabPossible(d, [tab('n', 'N', ['general'])])).toBe(true)
    expect(moreTabPossible(d, [tab('n', 'N', ['named:*'])])).toBe(false)
  })
})
