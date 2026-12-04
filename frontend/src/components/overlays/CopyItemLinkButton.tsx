/**
 * CopyItemLinkButton — copies an item's in-game link code (see itemLinkCode)
 * so the player can paste it into a tell or chat with Ctrl+V, which makes a
 * clickable link in game (needs Zeal's paste). Shows a check for a moment
 * after copying.
 */
import React, { useEffect, useState } from 'react'
import { Check, Link } from 'lucide-react'
import { itemLinkCode } from '../../lib/itemLink'

export default function CopyItemLinkButton({
  id,
  name,
  size,
  style,
}: {
  id: number
  name: string
  size: number
  style: React.CSSProperties
}): React.ReactElement {
  const [copied, setCopied] = useState(false)
  useEffect(() => {
    if (!copied) return
    const t = window.setTimeout(() => setCopied(false), 1500)
    return () => window.clearTimeout(t)
  }, [copied])

  return (
    <button
      onClick={() => {
        navigator.clipboard
          ?.writeText(itemLinkCode(id, name))
          .then(() => setCopied(true))
          .catch(() => {})
      }}
      title={
        copied
          ? 'Copied. Paste with Ctrl+V in a tell or chat to link it.'
          : 'Copy the item link. Paste with Ctrl+V in a tell or chat to link it (needs Zeal).'
      }
      style={style}
    >
      {copied ? <Check size={size} style={{ color: '#4ade80' }} /> : <Link size={size} />}
    </button>
  )
}
