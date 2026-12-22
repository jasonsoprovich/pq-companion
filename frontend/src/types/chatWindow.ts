// Mirrors backend/internal/chatwindow/models.go.

export type ChatMatchMode = 'simple' | 'regex'
export type ChatSimpleKind = 'starts' | 'contains' | 'exact'

export interface ChatSources {
  channels: string[]
  all_named?: boolean
  other?: boolean
  // Kinds of other line to take; omitted = every kind.
  other_kinds?: ChatLineKind[]
  // Whose combat, spell and pet-chatter lines to take; omitted = everyone's.
  other_who?: ChatLineWho[]
}

export type ChatLineKind = 'system' | 'combat' | 'alerts' | 'dots' | 'spells' | 'loot' | 'zeal' | 'misc'

// Whose a combat, spell or pet-chatter line is.
export type ChatLineWho = 'you' | 'pet' | 'others'

// A custom tab. Sources are channel keys, 'named:*' (any named channel),
// 'other' (every other line) or 'other:<kind>'.
export interface ChatTabDef {
  id: string
  name: string
  sources: string[]
  color?: string
  quiet?: boolean
}

export interface ChatRule {
  id: string
  name?: string
  enabled: boolean
  channel?: string
  speakers?: string[]
  mode: ChatMatchMode
  kind?: ChatSimpleKind
  text?: string
  color?: string
  pin_minutes?: number
}

export interface ChatAppearance {
  font_scale: number
  opacity: number
  show_timestamps: boolean
  show_channel: boolean
  channel_colors?: Record<string, string>
  // Your own lines: omitted = white, 'none' = the channel color, or a hex.
  self_color?: string
  // "Name: message" instead of "Name tells the guild, 'message'". Display
  // only; rules still match the full line.
  abbreviated?: boolean
  // Omitted = 'combined'.
  layout?: ChatLayout
  tell_tabs?: boolean
  // Tabs on the title bar's row, browser style (tabs layout only).
  tabs_in_title?: boolean
  // Clicking a tab of a collapsed window opens it; it folds back
  // peek_secs (default 4) after the cursor leaves. Needs tabs_in_title.
  peek_on_tab?: boolean
  peek_secs?: number
  max_tell_tabs?: number
  // Custom tabs in order; omitted = a tab per source.
  tabs?: ChatTabDef[]
  // Mutes the "More" tab custom tabs grow for lines in none of them.
  more_quiet?: boolean
  // Clicking an item link also copies its in-game link code.
  copy_link_on_click?: boolean
  // Item links off: item names show as plain text.
  no_item_links?: boolean
  // Fade the window while the cursor is over it, when clicks pass through.
  dim_on_hover?: boolean
  // How visible a dimmed window stays, 0.05–0.9; omitted = 0.15.
  dim_opacity?: number
  // How /con lines are colored; omitted = by level, like the game.
  con_style?: ChatConStyle
}

// 'word' also colors the faction word by standing, 'split' the whole
// faction half; 'off' leaves /con lines in the Misc color.
export type ChatConStyle = 'level' | 'word' | 'split' | 'off'

export type ChatConColor = 'green' | 'lightblue' | 'blue' | 'white' | 'yellow' | 'red'

export type ChatLayout = 'combined' | 'tabs'


export interface ChatWindowDef {
  id?: string
  name: string
  enabled: boolean
  characters?: string[]
  sources: ChatSources
  keep: ChatRule[]
  hide: ChatRule[]
  appearance: ChatAppearance
  max_lines: number
}

export interface ChatLine {
  seq: number
  ts: number
  character?: string
  channel: string
  // An other line's kind; omitted on chat.
  kind?: ChatLineKind
  who?: ChatLineWho
  direction?: string
  speaker?: string
  peer?: string
  message?: string
  text: string
  color?: string
  // A /con line's con color, when the NPC's level is known.
  con?: ChatConColor
  // Item links from Zeal's pipe chat. start is a UTF-16 offset into message
  // for chat lines, into text for other lines.
  links?: ChatItemLink[]
}

export interface ChatItemLink {
  item_id: number
  name: string
  start: number
}

export interface ChatPin {
  seq: number
  until: number
  line: ChatLine
}

export interface ChatWindowState {
  epoch: number
  seq: number
  lines: ChatLine[]
  pins: ChatPin[]
  // True while a Log Feed replay fills the window.
  replay?: boolean
}

export interface ChatWindow {
  def: ChatWindowDef & { id: string }
  state: ChatWindowState
}

export interface ChatWindowsState {
  windows: ChatWindow[]
  now: number
}

export interface ChatLinesBatch {
  id: string
  epoch: number
  lines: ChatLine[]
  pins: ChatPin[]
  replay?: boolean
}

export interface ChatLinesEvent {
  windows: ChatLinesBatch[]
  now: number
}

export type ChatVerdict = 'kept' | 'shown' | 'hidden' | 'filtered'

export interface ChatTestStep {
  line: string
  text: string
  verdict: ChatVerdict
  rule?: string
  color?: string
  pin?: boolean
}

export interface ChatTestResult {
  steps: ChatTestStep[]
  def?: ChatWindowDef
  error?: string
}

export interface ChatSuggestion {
  rule: ChatRule
  matches: number
}

export interface ChatWindowShare {
  format: string
  version: number
  windows: ChatWindowDef[]
}

export type ChatWindowAction =
  | { action: 'enable'; enabled: boolean }
  | { action: 'move'; value: number }
  | { action: 'clear' }
  | { action: 'appearance'; appearance: ChatAppearance }
