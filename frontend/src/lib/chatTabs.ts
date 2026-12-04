/**
 * Chat window tabs: which tabs a window in the tabs layout shows, which
 * lines belong to each, unread counting, and the tell conversation records
 * behind the per-player tabs. Pure helpers; useChatTabs holds the state.
 *
 * Tab ids:
 * - `ch:<channel>`: an automatic tab, one per source (`ch:tell` is every
 *   tell, `ch:other` every other line). Used when the window has no custom
 *   tabs.
 * - `t:<id>`: a custom tab (appearance.tabs), holding the lines of all its
 *   sources. A line can be in several.
 * - `more`: the leftover tab custom tabs grow when a line is in none of
 *   them.
 * - `tell:<peer>` (lowercased): one tell conversation.
 */
import type { ChatLine, ChatTabDef, ChatWindowDef } from '../types/chatWindow'
import {
  CHAT_CHANNELS,
  NAMED_WILDCARD,
  capitalize,
  channelColor,
  channelLabel,
  isOtherKey,
  isStandardChannel,
  lineKind,
  otherKeyKind,
  otherKindsOf,
} from './chatWindow'

export const TELLS_TAB = 'ch:tell'
export const MORE_TAB = 'more'
export const DEFAULT_MAX_TELL_TABS = 8
// Mirrors the backend's limits (models.go).
export const MAX_TABS = 20
export const MAX_TAB_NAME_LEN = 40
export const MAX_TAB_SOURCES = 50

export interface ChatTab {
  id: string
  label: string
  color: string
  // Set on a tell conversation tab (lowercased peer).
  peer?: string
  // Muted: no unread glow or count.
  quiet?: boolean
  // A custom tab's sources.
  sources?: string[]
}

// One tell conversation. Open tabs carry their last activity (line ts);
// closed ones the ts of their newest line when closed, so a snapshot only
// reopens them for a newer line. quiet mutes its tab and survives closing.
export interface ConvRecord {
  name: string
  open: boolean
  last: number
  closedAt?: number
  quiet?: boolean
}

export type Convs = Record<string, ConvRecord>

export function channelTabId(channel: string): string {
  return `ch:${channel}`
}

export function customTabId(id: string): string {
  return `t:${id}`
}

export function convTabId(peer: string): string {
  return `tell:${peer}`
}

export function isConvTab(id: string): boolean {
  return id.startsWith('tell:')
}

export function isCustomTab(id: string): boolean {
  return id.startsWith('t:')
}

// The other player in a tell: the sender of an incoming one, the
// recipient of one you sent.
export function tellPeer(l: ChatLine): string {
  return (l.peer || l.speaker || '').toLowerCase()
}

export function hasCustomTabs(def: ChatWindowDef): boolean {
  return (def.appearance.tabs?.length ?? 0) > 0
}

export function tellTabsOn(def: ChatWindowDef): boolean {
  return def.appearance.layout === 'tabs' && !!def.appearance.tell_tabs && def.sources.channels.includes('tell')
}

function isNamedChannel(channel: string): boolean {
  return channel !== 'other' && !isStandardChannel(channel)
}

// Whether a line belongs to one tab source.
export function sourceMatches(src: string, l: ChatLine): boolean {
  if (src === NAMED_WILDCARD) return isNamedChannel(l.channel)
  if (src === 'other') return l.channel === 'other'
  const kind = otherKeyKind(src)
  if (kind) return l.channel === 'other' && lineKind(l) === kind
  return l.channel === src
}

function inSources(sources: string[], l: ChatLine): boolean {
  return sources.some((s) => sourceMatches(s, l))
}

// ── tab lists ───────────────────────────────────────────────────────────────

// The automatic channel tabs: explicit sources (standard channels in the
// editor's order, then named ones as listed), then named channels seen in
// the lines when the window takes every named channel, then Other.
export function channelTabs(def: ChatWindowDef, lines: ChatLine[]): ChatTab[] {
  const src = def.sources.channels
  const keys: string[] = [
    ...CHAT_CHANNELS.map((c) => c.key).filter((k) => src.includes(k)),
    ...src.filter((k) => !isStandardChannel(k) && k !== 'other'),
  ]
  if (def.sources.all_named) {
    for (const l of lines) {
      const k = l.channel
      if (isNamedChannel(k) && !keys.includes(k)) keys.push(k)
    }
  }
  if (def.sources.other) keys.push('other')
  return keys.map((k) => ({ id: channelTabId(k), label: channelLabel(k), color: channelColor(def, k) }))
}

// A custom tab's color: its own, else its first source's.
export function customTabColor(def: ChatWindowDef, t: ChatTabDef): string {
  return t.color || channelColor(def, t.sources[0] ?? 'other')
}

// The custom tabs, plus the More tab when a line is in none of them.
export function customTabs(def: ChatWindowDef, lines: ChatLine[]): ChatTab[] {
  const defs = def.appearance.tabs ?? []
  const tabs: ChatTab[] = defs.map((t) => ({
    id: customTabId(t.id),
    label: t.name,
    color: customTabColor(def, t),
    quiet: !!t.quiet,
    sources: t.sources,
  }))
  if (lines.some((l) => !defs.some((t) => inSources(t.sources, l)))) {
    tabs.push({ id: MORE_TAB, label: 'More', color: 'rgba(255,255,255,0.6)', quiet: !!def.appearance.more_quiet })
  }
  return tabs
}

// Whether custom tabs leave any of the window's sources uncovered, so a
// More tab can appear. False when the tabs take everything (say an "Other"
// tab holding every other line), which makes muting More meaningless.
export function moreTabPossible(def: ChatWindowDef, tabs: ChatTabDef[]): boolean {
  const has = new Set(tabs.flatMap((t) => t.sources))
  const covered = (key: string): boolean => {
    if (has.has(key)) return true
    if (has.has(NAMED_WILDCARD) && isNamedChannel(key)) return true
    const kind = otherKeyKind(key)
    return !!kind && has.has('other')
  }
  if (def.sources.channels.some((k) => k !== 'other' && !covered(k))) return true
  if (def.sources.all_named && !has.has(NAMED_WILDCARD)) return true
  return otherKindsOf(def).some((k) => !covered(`other:${k}`))
}

// The window's tabs before any conversation.
export function baseTabs(def: ChatWindowDef, lines: ChatLine[]): ChatTab[] {
  return hasCustomTabs(def) ? customTabs(def, lines) : channelTabs(def, lines)
}

export function convTabs(def: ChatWindowDef, convs: Convs): ChatTab[] {
  const color = channelColor(def, 'tell')
  return Object.entries(convs)
    .filter(([, c]) => c.open)
    .sort((a, b) => b[1].last - a[1].last)
    .map(([peer, c]) => ({ id: convTabId(peer), label: c.name, color, peer, quiet: !!c.quiet }))
}

// How many tabs the window's sources make before any conversation, for
// deciding whether the tabs layout is worth offering. Each kind of other
// line counts, since a custom tab can split them.
export function sourceTabCount(def: ChatWindowDef): number {
  const kinds = otherKindsOf(def).length
  return channelTabs(def, []).length - (def.sources.other ? 1 : 0) + kinds + (def.sources.all_named ? 2 : 0)
}

export function tabsOffered(def: ChatWindowDef): boolean {
  if (hasCustomTabs(def) || sourceTabCount(def) >= 2) return true
  // Tells alone: tabs give each conversation its own tab.
  return def.sources.channels.includes('tell') && !def.sources.other && !def.sources.all_named
}

// ── membership ──────────────────────────────────────────────────────────────

// Whether a line belongs to a tab. tabs is the window's tab list, which the
// More tab needs (it holds lines in no custom tab).
export function lineInTab(tab: ChatTab, l: ChatLine, tabs: ChatTab[]): boolean {
  if (tab.peer !== undefined) return l.channel === 'tell' && tellPeer(l) === tab.peer
  if (tab.sources) return inSources(tab.sources, l)
  if (tab.id === MORE_TAB) return !tabs.some((t) => t.sources && inSources(t.sources, l))
  return l.channel === tab.id.slice('ch:'.length)
}

// The tabs (never conversations) that tells land in: their conversations'
// parents, which show the conversations' counts.
export function tellParents(tabs: ChatTab[]): ChatTab[] {
  const probe: ChatLine = { seq: 0, ts: 0, channel: 'tell', text: '' }
  return tabs.filter((t) => t.peer === undefined && lineInTab(t, probe, tabs))
}

// Lines per tab, for capping counts (Clear and scrollback eviction shrink
// a tab under its count).
export function tabLineCounts(tabs: ChatTab[], lines: ChatLine[]): Record<string, number> {
  const out: Record<string, number> = {}
  for (const t of tabs) out[t.id] = 0
  for (const l of lines) {
    for (const t of tabs) {
      if (lineInTab(t, l, tabs)) out[t.id]++
    }
  }
  return out
}

// ── unread counts ───────────────────────────────────────────────────────────
//
// Counts come only from live appends. The rules:
// - Lines you sent never count.
// - A line in the active tab counts nowhere: you can see it.
// - Otherwise it adds one to every unmuted tab it's in. With tell tabs on,
//   a tell counts only toward its conversation (the parents show the sum),
//   so it's never counted twice.
// - Selecting a tab zeroes its count; selecting a tell parent also zeroes
//   every conversation. Muting a tab zeroes its count.

export type Counts = Record<string, number>

export interface UnreadCtx {
  tabs: ChatTab[]
  active: string
  tellTabs: boolean
  // Whether a conversation is muted (its tab may not exist yet).
  convQuiet: (peer: string) => boolean
}

export function applyAppend(counts: Counts, lines: ChatLine[], ctx: UnreadCtx): Counts {
  const active = ctx.tabs.find((t) => t.id === ctx.active)
  const add: Counts = {}
  for (const l of lines) {
    if (l.direction === 'out') continue
    if (active && lineInTab(active, l, ctx.tabs)) continue
    if (ctx.tellTabs && l.channel === 'tell') {
      const p = tellPeer(l)
      if (p) {
        if (!ctx.convQuiet(p)) add[convTabId(p)] = (add[convTabId(p)] ?? 0) + 1
        continue
      }
    }
    for (const t of ctx.tabs) {
      if (t.peer === undefined && !t.quiet && lineInTab(t, l, ctx.tabs)) add[t.id] = (add[t.id] ?? 0) + 1
    }
  }
  if (Object.keys(add).length === 0) return counts
  const next = { ...counts }
  for (const [k, n] of Object.entries(add)) next[k] = (next[k] ?? 0) + n
  return next
}

export function selectTab(counts: Counts, id: string, ctx: Pick<UnreadCtx, 'tabs' | 'tellTabs'>): Counts {
  const next: Counts = { ...counts, [id]: 0 }
  if (ctx.tellTabs && tellParents(ctx.tabs).some((t) => t.id === id)) {
    for (const k of Object.keys(next)) if (isConvTab(k)) next[k] = 0
  }
  return next
}

export function muteTab(counts: Counts, id: string): Counts {
  if (!counts[id]) return counts
  return { ...counts, [id]: 0 }
}

// The count a tab shows: 0 when muted; a tell parent adds its
// conversations'. Each count is capped at the lines its tab holds.
export function shownUnread(
  id: string,
  counts: Counts,
  ctx: Pick<UnreadCtx, 'tabs' | 'tellTabs'>,
  lineCounts: Record<string, number>,
): number {
  const tab = ctx.tabs.find((t) => t.id === id)
  if (!tab || tab.quiet) return 0
  let n = Math.min(counts[id] ?? 0, lineCounts[id] ?? 0)
  if (ctx.tellTabs && tellParents(ctx.tabs).some((t) => t.id === id)) {
    for (const t of ctx.tabs) {
      if (t.peer !== undefined && !t.quiet) n += Math.min(counts[t.id] ?? 0, lineCounts[t.id] ?? 0)
    }
  }
  return n
}

// Where to go after closing the active conversation: its first parent,
// else the first tab.
export function afterConvClose(tabs: ChatTab[]): string {
  return tellParents(tabs)[0]?.id ?? tabs.find((t) => t.peer === undefined)?.id ?? ''
}

// The tab to show for a saved active id that no longer exists: an
// automatic `ch:<key>` id maps to the first custom tab that holds that
// channel (so turning automatic tabs into custom ones keeps your place),
// else the first tab.
export function resolveActive(saved: string, tabs: ChatTab[]): string {
  if (tabs.some((t) => t.id === saved)) return saved
  if (saved.startsWith('ch:')) {
    const key = saved.slice('ch:'.length)
    const hit = tabs.find((t) => t.sources?.includes(key))
    if (hit) return hit.id
  }
  return tabs[0]?.id ?? ''
}

// ── custom tab editing ──────────────────────────────────────────────────────

export function newTabId(): string {
  return Math.random().toString(36).slice(2, 10)
}

// materializeTabs turns the automatic tabs into custom ones, so a mute or a
// reorder has something to save: one tab per standard channel and Other,
// named channels (listed, then seen in the lines when the window takes them
// all) while there's room, and any rest in one "Channels" tab. Channels
// that don't fit, or that appear later, land in the More tab.
export function materializeTabs(def: ChatWindowDef, lines: ChatLine[]): ChatTabDef[] {
  const auto = channelTabs(def, lines).map((t) => t.id.slice('ch:'.length))
  const fixed = auto.filter((k) => isStandardChannel(k) || k === 'other')
  const named = auto.filter((k) => !fixed.includes(k))
  const room = MAX_TABS - 1 - fixed.length
  const own = named.length > room + 1 ? named.slice(0, room) : named
  const rest = named.slice(own.length, own.length + MAX_TAB_SOURCES)
  const mk = (k: string): ChatTabDef => ({ id: newTabId(), name: channelLabel(k), sources: [k] })
  const std = fixed.filter((k) => k !== 'other')
  const tabs = [...std.map(mk), ...own.map(mk)]
  if (rest.length) tabs.push({ id: newTabId(), name: 'Channels', sources: rest })
  if (fixed.includes('other')) tabs.push(mk('other'))
  return tabs
}

// The sources a tab editor offers: the window's chat channels, the
// wildcard when it takes every named channel, and its kinds of other line.
export function tabSourceOptions(def: ChatWindowDef, namedChannels: string[]): string[] {
  const out = [
    ...CHAT_CHANNELS.map((c) => c.key).filter((k) => def.sources.channels.includes(k)),
    ...def.sources.channels.filter((k) => !isStandardChannel(k) && k !== 'other'),
  ]
  if (def.sources.all_named) {
    out.push(NAMED_WILDCARD)
    for (const c of namedChannels) if (!isStandardChannel(c) && !out.includes(c)) out.push(c)
  }
  const kinds = otherKindsOf(def)
  if (kinds.length) out.push('other', ...kinds.map((k) => `other:${k}`))
  return out
}

// Whether a tab source is still something the window takes.
export function sourceOffered(def: ChatWindowDef, src: string): boolean {
  if (src === NAMED_WILDCARD) return !!def.sources.all_named
  if (src === 'other') return !!def.sources.other
  const kind = otherKeyKind(src)
  if (kind) return otherKindsOf(def).includes(kind)
  if (isOtherKey(src)) return false
  if (def.sources.channels.includes(src)) return true
  return !!def.sources.all_named && isNamedChannel(src)
}

// ── tell conversations ──────────────────────────────────────────────────────

function displayName(l: ChatLine): string {
  return capitalize(l.peer || l.speaker || '')
}

// openConv opens (or reopens) a conversation for a live tell, whatever its
// time. Returns the same object when nothing changed.
export function openConv(convs: Convs, l: ChatLine): Convs {
  const p = tellPeer(l)
  if (!p) return convs
  const c = convs[p]
  if (c?.open && c.last >= l.ts) return convs
  return { ...convs, [p]: { ...c, name: c?.name || displayName(l), open: true, last: Math.max(c?.last ?? 0, l.ts) } }
}

// discoverConvs applies a snapshot's tells: a new peer opens, a closed one
// reopens only for a line newer than when it was closed, an open one
// tracks its latest activity.
export function discoverConvs(convs: Convs, lines: ChatLine[]): Convs {
  let out = convs
  for (const l of lines) {
    if (l.channel !== 'tell') continue
    const p = tellPeer(l)
    if (!p) continue
    const c = out[p]
    if (c && !c.open && l.ts <= (c.closedAt ?? 0)) continue
    if (c?.open && c.last >= l.ts) continue
    out = { ...out, [p]: { ...c, name: c?.name || displayName(l), open: true, last: Math.max(c?.last ?? 0, l.ts) } }
  }
  return out
}

export function closeConv(convs: Convs, peer: string, lines: ChatLine[]): Convs {
  const c = convs[peer]
  if (!c || !c.open) return convs
  let newest = c.last
  for (const l of lines) {
    if (l.channel === 'tell' && tellPeer(l) === peer && l.ts > newest) newest = l.ts
  }
  return { ...convs, [peer]: { ...c, open: false, closedAt: newest } }
}

export function setConvQuiet(convs: Convs, peer: string, quiet: boolean): Convs {
  const c = convs[peer]
  if (!c || !!c.quiet === quiet) return convs
  return { ...convs, [peer]: { ...c, quiet: quiet || undefined } }
}

// enforceCap closes the least recently active conversations with nothing
// unread until no more than cap are open. Unread ones are never closed, so
// the cap can be exceeded until they're read.
export function enforceCap(
  convs: Convs,
  cap: number,
  unread: (peer: string) => number,
  keep: string | null,
  lines: ChatLine[],
): Convs {
  const open = Object.entries(convs).filter(([, c]) => c.open).sort((a, b) => a[1].last - b[1].last)
  let extra = open.length - cap
  let out = convs
  for (const [peer] of open) {
    if (extra <= 0) break
    if (peer === keep || unread(peer) > 0) continue
    out = closeConv(out, peer, lines)
    extra--
  }
  return out
}
