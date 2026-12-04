/**
 * In-game item link codes. The client writes a link as 0x12, one digit
 * (0), the item id as 6 digits, the item name, 0x12. Zeal's Ctrl+V paste in
 * the chat box keeps those hidden markers, so pasting this text makes a real
 * link (the base client has no paste). The name must be the database name.
 */
const MARKER = '\u0012'

export function itemLinkCode(id: number, name: string): string {
  return `${MARKER}0${String(id).padStart(6, '0')}${name}${MARKER}`
}
