import { describe, expect, it } from 'vitest'
import { itemLinkCode } from './itemLink'

describe('itemLinkCode', () => {
  it('wraps the padded id and name in link markers', () => {
    expect(itemLinkCode(13073, 'Bone Chips')).toBe('\u00120013073Bone Chips\u0012')
  })
})
