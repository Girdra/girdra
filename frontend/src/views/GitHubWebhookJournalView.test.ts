import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

const mocks = vi.hoisted(() => ({
  connectors: vi.fn(),
  githubWebhookEvents: vi.fn(),
  githubSyncErrors: vi.fn(),
}))
vi.mock('@/lib/api', () => ({ api: mocks }))

const View = (await import('./GitHubWebhookJournalView.vue')).default
const SelectField = (await import('@/components/ds/SelectField.vue')).default

const events = [
  {
    deliveryId: 'delivery-accepted',
    event: 'pull_request',
    repository: 'acme/girdra',
    status: 'processed',
    attempts: 1,
    receivedAt: '2026-12-05T09:00:00Z',
  },
  {
    deliveryId: 'delivery-failed',
    event: 'workflow_run',
    repository: 'acme/girdra',
    status: 'failed',
    attempts: 3,
    lastError: 'Girdra item HS-771 was not found.',
    receivedAt: '2026-12-05T10:00:00Z',
  },
  {
    deliveryId: 'delivery-coded-failure',
    event: 'workflow_run',
    repository: 'acme/girdra',
    status: 'failed',
    attempts: 2,
    lastError: 'legacy fallback',
    lastErrorDetail: {
      code: 'github_transition_item_missing',
      message: 'legacy fallback',
      params: { item: 'HS-771', number: '9' },
    },
    receivedAt: '2026-12-05T10:30:00Z',
  },
]
const syncErrors = [
  {
    id: 'sync-error-1',
    repository: 'acme/girdra',
    code: 'github_issue_not_synced',
    message: 'Girdra item HS-771 was not found for the workflow transition.',
    params: { number: '771', reason: 'workflow transition failed' },
    occurredAt: '2026-12-05T11:00:00Z',
  },
]

describe('GitHubWebhookJournalView', () => {
  it('shows the callbacks and synchronization errors then filters their status', async () => {
    mocks.connectors.mockResolvedValue([{ id: 'github-1', provider: 'github' }])
    mocks.githubWebhookEvents.mockImplementation(async (_connectorId: string, status: string) =>
      status ? events.filter((event) => event.status === status) : events,
    )
    mocks.githubSyncErrors.mockResolvedValue(syncErrors)

    const wrapper = mount(View)
    await flushPromises()

    expect(mocks.githubWebhookEvents).toHaveBeenCalledWith('github-1', '')
    expect(mocks.githubSyncErrors).toHaveBeenCalledWith('github-1')
    expect(wrapper.text()).toContain('Accepted')
    expect(wrapper.text()).toContain('Error')
    expect(wrapper.text()).toContain('Girdra item HS-771 was not found.')
    expect(wrapper.text()).toContain(
      'Pull request #9 mentions the item HS-771, which does not exist.',
    )
    expect(wrapper.text()).toContain('Issue #771 was not synchronized: workflow transition failed')

    const filter = wrapper.findComponent(SelectField)
    filter.vm.$emit('update:modelValue', 'failed')
    await flushPromises()

    expect(mocks.githubWebhookEvents).toHaveBeenLastCalledWith('github-1', 'failed')
    expect(mocks.githubSyncErrors).toHaveBeenLastCalledWith('github-1')
    expect(wrapper.text()).toContain('Girdra item HS-771 was not found.')
    expect(wrapper.text()).not.toContain('pull_request')

    filter.vm.$emit('update:modelValue', 'processed')
    await flushPromises()

    expect(mocks.githubWebhookEvents).toHaveBeenLastCalledWith('github-1', 'processed')
    expect(wrapper.text()).toContain('pull_request')
    expect(wrapper.text()).not.toContain('Girdra item HS-771 was not found.')
  })
})
