// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { applyEmailMode, createEmailConversationSchema, pickLogInbox } from './emailConversationMode'

const values = {
  inbox_id: '1', team_id: null, agent_id: null, send_from: 'support@example.com',
  subject: 'Phone call', content: '<p>Customer called</p>', contact_email: 'customer@example.com',
  cc: 'copy@example.com, second@example.com', bcc: 'hidden@example.com', first_name: 'Customer', last_name: ''
}
const schemaFor = (logOnly) =>
  createEmailConversationSchema({ t: (key) => key, isEmailInbox: (id) => id === '1', isLogOnly: () => logOnly })
const errorPaths = (result) => result.error.issues.map((issue) => issue.path.join('.'))

describe('email conversation validation', () => {
  it('rejects invalid CC and BCC addresses when sending', () => {
    const result = schemaFor(false).safeParse({ ...values, cc: 'unfinished', bcc: 'also unfinished' })
    expect(errorPaths(result)).toEqual(['cc', 'bcc'])
  })

  it('ignores hidden CC and BCC when logging', () => {
    expect(schemaFor(true).safeParse({ ...values, cc: 'unfinished', bcc: 'also unfinished' }).success).toBe(true)
  })

  it('still requires the contact, name and an email inbox when logging', () => {
    const result = schemaFor(true).safeParse({ ...values, inbox_id: '2', contact_email: 'nope', first_name: '' })
    expect(errorPaths(result)).toEqual(['inbox_id', 'contact_email', 'first_name'])
  })
})

describe('email conversation payload', () => {
  it('sends an email as agent with its copies and sender address', () => {
    expect(applyEmailMode(values, false)).toEqual({
      ...values,
      cc: ['copy@example.com', 'second@example.com'],
      bcc: ['hidden@example.com'],
      initiator: 'agent'
    })
  })

  it('logs as contact without copies or sender address', () => {
    const payload = applyEmailMode(values, true)
    expect(payload).not.toHaveProperty('send_from')
    expect(payload).toMatchObject({ cc: [], bcc: [], initiator: 'contact', contact_email: 'customer@example.com' })
  })
})

describe('log inbox preselection', () => {
  it('keeps an inbox that is already selected', () => {
    expect(pickLogInbox(['1', '2'], '2', '1')).toBe('2')
  })

  it('falls back to the last inbox used for logging', () => {
    expect(pickLogInbox(['1', '2'], null, '2')).toBe('2')
  })

  it('selects the only email inbox', () => {
    expect(pickLogInbox(['1'], null, '9')).toBe('1')
  })

  it('leaves the choice open when the last inbox is gone', () => {
    expect(pickLogInbox(['1', '2'], null, '9')).toBe(null)
  })
})
