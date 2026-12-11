// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick } from 'vue'

const { getMergeCandidates, getLinkCandidates, emit } = vi.hoisted(() => ({
  getMergeCandidates: vi.fn(),
  getLinkCandidates: vi.fn(),
  emit: vi.fn()
}))
vi.mock('@main/api', () => ({ default: { getMergeCandidates, getLinkCandidates } }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key) => key }) }))
vi.mock('@main/composables/useEmitter', () => ({ useEmitter: () => ({ emit }) }))
import ConversationSearch from './ConversationSearch.vue'

const conversation = (ref, inbox = 'Support mail') => ({
  uuid: `uuid-${ref}`,
  reference_number: String(ref),
  subject: `Subject ${ref}`,
  status: 'Open',
  inbox_name: inbox,
  contact: { first_name: 'Carla' }
})
const respond = (results) => ({ data: { data: results } })

let app
let root
const settle = async () => {
  for (let i = 0; i < 10; i++) await nextTick()
}
afterEach(() => {
  app?.unmount()
  root?.remove()
  vi.clearAllMocks()
  vi.useRealTimers()
})

const mount = async (props = {}) => {
  const onSelect = vi.fn()
  root = document.createElement('div')
  document.body.append(root)
  app = createApp({
    render: () => h(ConversationSearch, { sourceUuid: 'source', onSelect, ...props })
  })
  app.mount(root)
  await settle()
  return onSelect
}

const type = async (value) => {
  const input = root.querySelector('input')
  input.value = value
  input.dispatchEvent(new Event('input'))
  await settle()
}
const pressEnter = async () => {
  root.querySelector('input').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }))
  await settle()
}

describe('ConversationSearch', () => {
  it('searches the merge candidates of the same inbox with sameInbox', async () => {
    getMergeCandidates.mockResolvedValue(respond([conversation(101)]))
    await mount({ sameInbox: true })
    expect(getMergeCandidates).toHaveBeenCalledWith('source', '')
    expect(getLinkCandidates).not.toHaveBeenCalled()
    expect(root.textContent).toContain('Subject 101')
    expect(root.textContent).not.toContain('Support mail')
  })

  it('searches the link candidates of all inboxes and shows their inbox', async () => {
    getLinkCandidates.mockResolvedValue(respond([conversation(106, 'Sales mail')]))
    await mount()
    expect(getLinkCandidates).toHaveBeenCalledWith('source', '')
    expect(getMergeCandidates).not.toHaveBeenCalled()
    expect(root.textContent).toContain('Sales mail')
  })

  it('picks the top result of the typed term on Enter', async () => {
    vi.useFakeTimers()
    getLinkCandidates.mockResolvedValueOnce(respond([conversation(101), conversation(103)]))
    const onSelect = await mount()

    getLinkCandidates.mockResolvedValueOnce(respond([conversation(103)]))
    await type('#103')
    await pressEnter()
    expect(onSelect).not.toHaveBeenCalled()

    await vi.advanceTimersByTimeAsync(250)
    await settle()
    expect(getLinkCandidates).toHaveBeenLastCalledWith('source', '#103')
    await pressEnter()
    expect(onSelect).toHaveBeenCalledWith(expect.objectContaining({ uuid: 'uuid-103' }))
  })

  it('does not pick anything while disabled', async () => {
    getLinkCandidates.mockResolvedValue(respond([conversation(101)]))
    const onSelect = await mount({ disabled: true })
    await pressEnter()
    expect(onSelect).not.toHaveBeenCalled()
  })
})
