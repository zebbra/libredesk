import { describe, expect, it } from 'vitest'
import { mergedFrom, sameMergeOrigin, withFormerMessages } from './mergedMessages.js'

const moved = {
  uuid: 'm1',
  meta: { merged_from_conversation_uuid: 'source', merged_from_reference_number: '101' }
}

describe('mergedFrom', () => {
  it('names the source of a moved message in the target', () => {
    expect(mergedFrom(moved, 'target')).toEqual({ uuid: 'source', referenceNumber: '101' })
  })

  it('is empty in the source and for messages that were never merged', () => {
    expect(mergedFrom(moved, 'source')).toBeNull()
    expect(mergedFrom({ uuid: 'm2', meta: {} }, 'target')).toBeNull()
    expect(mergedFrom({ uuid: 'm3' }, 'target')).toBeNull()
  })
})

describe('withFormerMessages', () => {
  const own = [{ uuid: 'activity', type: 'activity' }]

  it('puts former messages first and marks them', () => {
    const rows = withFormerMessages([moved], own)
    expect(rows.map(m => m.uuid)).toEqual(['m1', 'activity'])
    expect(rows[0].former).toBe(true)
    expect(rows[1].former).toBeUndefined()
    expect(moved.former).toBeUndefined()
  })

  it('keeps the messages as they are without former messages', () => {
    expect(withFormerMessages([], own)).toBe(own)
    expect(withFormerMessages(undefined, own)).toBe(own)
  })
})

describe('sameMergeOrigin', () => {
  it('separates messages of different origins', () => {
    expect(sameMergeOrigin(moved, { ...moved, uuid: 'm2' })).toBe(true)
    expect(sameMergeOrigin(moved, { uuid: 'm2', meta: {} })).toBe(false)
    expect(sameMergeOrigin({ ...moved, former: true }, moved)).toBe(false)
    expect(sameMergeOrigin({ meta: {} }, {})).toBe(true)
  })
})
