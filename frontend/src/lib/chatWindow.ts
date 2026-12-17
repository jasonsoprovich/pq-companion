/**
 * Chat Windows helpers shared by the popout page, the hub card and the
 * editor: channel labels and colors, presets for "+ New chat window", and
 * the window key.
 */
import type {
  ChatConStyle, ChatItemLink, ChatLine, ChatLineKind, ChatLineWho, ChatRule,
  ChatWindow, ChatWindowDef,
} from '../types/chatWindow'
import { CON_HEX } from './conColor'
import { BUCKET_COLOR, type FactionBucket } from './factionBuckets'

export const CHAT_WINDOW_COLOR = '#34d399'

export function chatWindowKey(id: string): string {
  return `chatWindow:${id}`
}

// The standard channels, in the order the editor lists them.
export const CHAT_CHANNELS: { key: string; label: string; tag: string }[] = [
  { key: 'tell', label: 'Tells', tag: 'Tell' },
  { key: 'guild', label: 'Guild', tag: 'Guild' },
  { key: 'group', label: 'Group', tag: 'Group' },
  { key: 'raid', label: 'Raid', tag: 'Raid' },
  { key: 'say', label: 'Say', tag: 'Say' },
  { key: 'ooc', label: 'OOC', tag: 'OOC' },
  { key: 'shout', label: 'Shout', tag: 'Shout' },
  { key: 'auction', label: 'Auction', tag: 'Auc' },
]

const STANDARD = new Set(CHAT_CHANNELS.map((c) => c.key))

export function isStandardChannel(key: string): boolean {
  return STANDARD.has(key)
}

// The kinds other log lines are sorted into, in the editor's order.
export const OTHER_KINDS: { kind: ChatLineKind; label: string; hint: string }[] = [
  { kind: 'system', label: 'System', hint: 'Zoning, MOTDs, camping, experience' },
  { kind: 'combat', label: 'Combat', hint: 'Hits, misses, deaths' },
  { kind: 'alerts', label: 'NPC alerts', hint: 'Rampage, flurry, enrage and frenzy' },
  { kind: 'dots', label: 'Your DoTs', hint: 'Your own damage-over-time ticks' },
  { kind: 'spells', label: 'Spells', hint: 'Casts, landings, fades, heals' },
  { kind: 'loot', label: 'Loot', hint: 'Looting and coin' },
  { kind: 'zeal', label: 'Zeal tags', hint: 'Zeal’s nameplate tag and map messages in raid and group say' },
  { kind: 'misc', label: 'Misc', hint: 'Everything else' },
]

// Whose combat, spell and pet-chatter lines a window can take.
export const OTHER_WHOS: { who: ChatLineWho; label: string; hint: string }[] = [
  { who: 'you', label: 'Yours', hint: 'By you, on you, or your own spells landing' },
  { who: 'pet', label: 'Your pet’s', hint: 'Your pet’s fighting and chatter' },
  { who: 'others', label: 'Others’', hint: 'Everyone else, their pets included' },
]

// The Whos a window takes (every one when other_who is omitted).
export function otherWhoOf(def: ChatWindowDef): ChatLineWho[] {
  const picked = def.sources.other_who
  return picked?.length ? OTHER_WHOS.map((o) => o.who).filter((w) => picked.includes(w)) : OTHER_WHOS.map((o) => o.who)
}

export const NAMED_WILDCARD = 'named:*'

export function otherKey(kind: ChatLineKind): string {
  return `other:${kind}`
}

// The kind in a category key ('other:combat' → 'combat'), null for plain
// 'other' or a key that isn't a category.
export function otherKeyKind(key: string): ChatLineKind | null {
  if (!key.startsWith('other:')) return null
  const k = key.slice('other:'.length)
  return OTHER_KINDS.some((o) => o.kind === k) ? (k as ChatLineKind) : null
}

// 'other' or 'other:<kind>'.
export function isOtherKey(key: string): boolean {
  return key === 'other' || otherKeyKind(key) !== null
}

// The kinds of other line a window takes (none when it takes no other
// lines; every kind when other_kinds is omitted).
export function otherKindsOf(def: ChatWindowDef): ChatLineKind[] {
  if (!def.sources.other) return []
  const picked = def.sources.other_kinds
  return picked?.length ? OTHER_KINDS.map((o) => o.kind).filter((k) => picked.includes(k)) : OTHER_KINDS.map((o) => o.kind)
}

// An other line's kind; misc when unset (stored before kinds existed).
export function lineKind(l: ChatLine): ChatLineKind {
  return l.kind ?? 'misc'
}

// The key a line's color comes from: its channel, or 'other:<kind>'.
export function lineColorKey(l: ChatLine): string {
  return l.channel === 'other' ? otherKey(lineKind(l)) : l.channel
}

// trimBuckets keeps the newest max chat lines and the newest max other
// lines, in order (mirrors the backend, so a combat flood can't push chat
// out of a window that takes both).
export function trimBuckets(lines: ChatLine[], max: number): ChatLine[] {
  if (max <= 0 || lines.length <= max) return lines
  let chat = 0
  let other = 0
  for (const l of lines) {
    if (l.channel === 'other') other++
    else chat++
  }
  if (chat <= max && other <= max) return lines
  let dropChat = chat - max
  let dropOther = other - max
  return lines.filter((l) => {
    if (l.channel === 'other') {
      if (dropOther > 0) { dropOther--; return false }
    } else if (dropChat > 0) {
      dropChat--
      return false
    }
    return true
  })
}

// Default text colors, close to EQ's own chat colors.
export const DEFAULT_CHANNEL_COLORS: Record<string, string> = {
  tell: '#e879f9',
  guild: '#4ade80',
  group: '#7dd3fc',
  raid: '#fb923c',
  say: '#e5e7eb',
  ooc: '#a3e635',
  shout: '#f87171',
  auction: '#86efac',
  named: '#67e8f9',
  other: '#a1a1aa',
  // Like EQ's MOTD yellow. Other kinds default to the Other gray.
  'other:system': '#facc15',
  'other:dots': '#c084fc',
  // Red, like the game's rampage and enrage lines.
  'other:alerts': '#f87171',
}

export function capitalize(s: string): string {
  return s ? s.charAt(0).toUpperCase() + s.slice(1) : s
}

export function channelLabel(key: string): string {
  if (key === 'other') return 'Other'
  if (key === NAMED_WILDCARD) return 'Any named channel'
  const kind = otherKeyKind(key)
  if (kind) return OTHER_KINDS.find((o) => o.kind === kind)!.label
  return CHAT_CHANNELS.find((c) => c.key === key)?.label ?? capitalize(key)
}

// The text a window shows for a line: the full log text, or with
// abbreviated chat on, "Name: message" ("To Name: message" for a tell you
// sent). Other lines always show in full.
export function displayText(def: ChatWindowDef, l: ChatLine): string {
  if (!def.appearance.abbreviated || l.channel === 'other' || !l.speaker || l.message == null) return l.text
  if (l.channel === 'tell' && l.direction === 'out') return `To ${l.peer || '?'}: ${l.message}`
  return `${l.speaker}: ${l.message}`
}

export interface LineSegment {
  text: string
  link?: ChatItemLink
  color?: string
}

// /con's faction half, split around the words that name the standing:
// [before, words, after]. The level half follows " -- ".
const CON_FACTION: { re: RegExp; bucket: FactionBucket }[] = [
  { re: /^(.+? scowls at you, )(ready to attack)()/, bucket: 'scowling' },
  { re: /^(.+? glares at you )(threateningly)()/, bucket: 'threatening' },
  { re: /^(.+? glowers at you )(dubiously)()/, bucket: 'dubious' },
  { re: /^(.+? looks your way )(apprehensively)()/, bucket: 'apprehensive' },
  { re: /^(.+? regards you )(indifferently)()/, bucket: 'indifferent' },
  { re: /^(.+? judges you )(amiably)()/, bucket: 'amiable' },
  { re: /^(.+? )(kindly)( considers you)/, bucket: 'kindly' },
  { re: /^(.+? looks upon you )(warmly)()/, bucket: 'warmly' },
  { re: /^(.+? regards you )(as an ally)()/, bucket: 'ally' },
]

export const CON_STYLES: { style: ChatConStyle; label: string; hint: string }[] = [
  { style: 'level', label: 'By level', hint: 'Like the game: the whole line in its con color' },
  { style: 'word', label: 'Level + faction word', hint: 'Con color, with the standing word (“ready to attack”) in its faction color' },
  { style: 'split', label: 'Faction, then level', hint: 'The faction half in its faction color, the rest in its con color' },
  { style: 'off', label: 'Off', hint: 'The Misc color, like any other line' },
]

export function conStyle(def: ChatWindowDef): ChatConStyle {
  return def.appearance.con_style ?? 'level'
}

// A /con line cut into colored parts for the word and split styles; null
// when the line isn't a /con line or the style colors it whole.
export function conSegments(def: ChatWindowDef, l: ChatLine): LineSegment[] | null {
  const style = conStyle(def)
  if (l.channel !== 'other' || l.color || (style !== 'word' && style !== 'split')) return null
  for (const { re, bucket } of CON_FACTION) {
    const m = re.exec(l.text)
    if (!m) continue
    const fc = BUCKET_COLOR[bucket]
    const level = l.con ? CON_HEX[l.con] : undefined
    const [, before, words, after] = m
    const rest = l.text.slice(m[0].length)
    if (style === 'word') {
      return [
        { text: before, color: level },
        { text: words, color: fc },
        { text: after + rest, color: level },
      ]
    }
    const cut = rest.indexOf(' -- ')
    const half = cut < 0 ? rest.length : cut
    return [
      { text: before + words + after + rest.slice(0, half), color: fc },
      { text: rest.slice(half), color: level },
    ]
  }
  return null
}

// The shown text (displayText) split around its item links. A link whose
// offset doesn't land on its name is left as text, never a wrong link.
export function lineSegments(def: ChatWindowDef, l: ChatLine): LineSegment[] {
  const shown = displayText(def, l)
  if (!l.links?.length || def.appearance.no_item_links) return conSegments(def, l) ?? [{ text: shown }]
  let base: number
  if (l.channel === 'other') {
    base = shown === l.text ? 0 : -1
  } else {
    const msg = l.message ?? ''
    if (shown === l.text) {
      const q = shown.lastIndexOf(`'${msg}'`)
      base = q < 0 ? -1 : q + 1
    } else {
      base = shown.endsWith(msg) ? shown.length - msg.length : -1
    }
  }
  if (base < 0) return [{ text: shown }]
  const out: LineSegment[] = []
  let pos = 0
  for (const k of [...l.links].sort((a, b) => a.start - b.start)) {
    const s = base + k.start
    if (s < pos || shown.slice(s, s + k.name.length) !== k.name) continue
    if (s > pos) out.push({ text: shown.slice(pos, s) })
    out.push({ text: k.name, link: k })
    pos = s + k.name.length
  }
  if (pos < shown.length) out.push({ text: shown.slice(pos) })
  return out
}

// The other player on a chat line, for "Copy /tell": the speaker of an
// incoming line, the recipient of a tell you sent. Null when there's no
// other player (your own channel chat, other log lines).
export function replyName(l: ChatLine): string | null {
  if (l.channel === 'other') return null
  if (l.direction === 'out') return l.channel === 'tell' && l.peer ? l.peer : null
  return l.speaker || null
}

export function channelTag(key: string): string {
  if (isOtherKey(key)) return ''
  return CHAT_CHANNELS.find((c) => c.key === key)?.tag ?? capitalize(key)
}

// A channel's or category's color. A category ('other:<kind>') takes its
// own color, then the window's Other color (so a color saved before kinds
// existed still applies to every kind), then its default, then the Other
// default. Named channels (and 'named:*') share the named color.
export function channelColor(def: ChatWindowDef, key: string): string {
  const colors = def.appearance.channel_colors
  const own = colors?.[key]
  if (own) return own
  if (isOtherKey(key)) {
    return colors?.other ?? DEFAULT_CHANNEL_COLORS[key] ?? DEFAULT_CHANNEL_COLORS.other
  }
  if (!STANDARD.has(key)) return colors?.named ?? DEFAULT_CHANNEL_COLORS.named
  return DEFAULT_CHANNEL_COLORS[key] ?? DEFAULT_CHANNEL_COLORS.other
}

// Font size: stored as a scale of a 12 px base (font_scale), shown and
// picked in pixels. Electron scales CSS px with the Windows display scale,
// so a size looks the same next to the game at any resolution.
export const CHAT_BASE_FONT_PX = 12
export const CHAT_FONT_PX_MIN = 6
export const CHAT_FONT_PX_MAX = 36
export const CHAT_FONT_PX_CHOICES = [9, 10, 11, 12, 13, 14, 15, 16, 18, 20, 22, 24, 28, 32]

export function fontPx(scale: number | undefined): number {
  return Math.round(CHAT_BASE_FONT_PX * (scale || 1))
}

export function scaleForPx(px: number): number {
  const clamped = Math.max(CHAT_FONT_PX_MIN, Math.min(CHAT_FONT_PX_MAX, Math.round(px)))
  return Math.round((clamped / CHAT_BASE_FONT_PX) * 10000) / 10000
}

export const DEFAULT_SELF_COLOR = '#ffffff'
export const SELF_COLOR_NONE = 'none'

// The color for your own lines, or null when they use the channel color.
export function selfColor(def: ChatWindowDef): string | null {
  const c = def.appearance.self_color
  if (c === SELF_COLOR_NONE) return null
  return c || DEFAULT_SELF_COLOR
}

// A line's text color: a keep rule's highlight, then your own color for
// lines you sent, then the channel color.
export function lineColor(def: ChatWindowDef, l: ChatLine): string {
  if (l.color) return l.color
  if (l.con && conStyle(def) !== 'off') return CON_HEX[l.con]
  if (l.direction === 'out') {
    const own = selfColor(def)
    if (own) return own
  }
  return channelColor(def, lineColorKey(l))
}

// A line's channel tag color: the highlight, else always the channel color,
// so your own lines still show which channel they went to.
export function tagColor(def: ChatWindowDef, l: ChatLine): string {
  return l.color || channelColor(def, lineColorKey(l))
}

export function formatTime(ts: number): string {
  const d = new Date(ts)
  const pad = (n: number): string => String(n).padStart(2, '0')
  return `${pad(d.getHours())}:${pad(d.getMinutes())}`
}

function ruleId(): string {
  return Math.random().toString(36).slice(2, 10)
}

// "Mentions me": keep (and highlight, and pin) any line with my name.
export function mentionsMeRule(): ChatRule {
  return {
    id: ruleId(),
    name: 'Mentions me',
    enabled: true,
    mode: 'simple',
    kind: 'contains',
    text: '{c}',
    color: '#facc15',
    pin_minutes: 2,
  }
}

export function blankRule(keep: boolean): ChatRule {
  return {
    id: ruleId(),
    name: '',
    enabled: true,
    mode: 'simple',
    kind: 'contains',
    text: '',
    ...(keep ? { color: '#facc15' } : {}),
  }
}

export type ChatPreset = 'guild' | 'raid' | 'tells' | 'everything' | 'blank'

export const CHAT_PRESETS: { id: ChatPreset; label: string; blurb: string }[] = [
  { id: 'guild', label: 'Guild chat', blurb: 'Guild and officer chat, your name highlighted.' },
  { id: 'raid', label: 'Raid callouts', blurb: 'Raid and group chat. Lines with your name are pinned for 2 minutes.' },
  { id: 'tells', label: 'Tells', blurb: 'Tells in and out, so none get lost in spam.' },
  {
    id: 'everything',
    label: 'All chat in tabs',
    blurb: 'Replaces the game’s chat window: a Social tab with every channel and system messages, a Guild tab, and a muted Combat tab.',
  },
  { id: 'blank', label: 'Blank', blurb: 'Pick channels and rules yourself.' },
]

export function presetDef(preset: ChatPreset): ChatWindowDef {
  const base: ChatWindowDef = {
    name: 'Chat',
    enabled: true,
    sources: { channels: [] },
    keep: [],
    hide: [],
    appearance: { font_scale: 1, opacity: 0.85, show_timestamps: true, show_channel: true },
    max_lines: 300,
  }
  switch (preset) {
    case 'guild':
      return { ...base, name: 'Guild', sources: { channels: ['guild'] }, keep: [{ ...mentionsMeRule(), pin_minutes: 0 }] }
    case 'raid':
      return { ...base, name: 'Raid', sources: { channels: ['raid', 'group'] }, keep: [mentionsMeRule()] }
    case 'tells':
      return { ...base, name: 'Tells', sources: { channels: ['tell'] }, appearance: { ...base.appearance, show_channel: false } }
    case 'everything':
      return {
        ...base,
        name: 'Chat',
        sources: {
          channels: ['tell', 'guild', 'group', 'raid', 'say', 'ooc', 'shout', 'auction'],
          all_named: true,
          other: true,
        },
        keep: [{ ...mentionsMeRule(), pin_minutes: 0 }],
        appearance: {
          ...base.appearance,
          layout: 'tabs',
          tabs: [
            {
              id: 'social',
              name: 'Social',
              sources: ['tell', 'guild', 'group', 'raid', 'say', 'ooc', 'shout', 'auction', 'other:system', 'other:loot'],
            },
            { id: 'guild', name: 'Guild', sources: ['guild'] },
            { id: 'channels', name: 'Channels', sources: [NAMED_WILDCARD] },
            { id: 'combat', name: 'Combat', sources: ['other:combat', 'other:alerts', 'other:dots', 'other:spells', 'other:misc'], quiet: true },
          ],
        },
        max_lines: 500,
      }
    default:
      return { ...base, sources: { channels: ['guild', 'raid', 'group', 'tell'] } }
  }
}

export function chatWindowBlurb(w: ChatWindow): string {
  if (!w.def.enabled) return 'Paused.'
  const src = [
    ...w.def.sources.channels.map(channelLabel),
    ...(w.def.sources.all_named ? ['all named channels'] : []),
    ...(w.def.sources.other
      ? [w.def.sources.other_kinds?.length
          ? `other lines (${otherKindsOf(w.def).map((k) => channelLabel(otherKey(k)).toLowerCase()).join(', ')})`
          : 'other log lines']
      : []),
    ...(w.def.sources.other && w.def.sources.other_who?.length
      ? [`only ${otherWhoOf(w.def).map((x) => OTHER_WHOS.find((o) => o.who === x)!.label.toLowerCase()).join(' & ')} fights and spells`]
      : []),
  ]
  const rules = w.def.keep.length + w.def.hide.length
  return `${src.join(', ') || 'No sources'}${rules ? ` · ${rules} ${rules === 1 ? 'rule' : 'rules'}` : ''}`
}
