import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '@/lib/api'
import SampleDataCard from './SampleDataCard.vue'

async function mountCard(items: number) {
  vi.spyOn(api, 'sampleData').mockResolvedValue({ items })
  const wrapper = mount(SampleDataCard)
  await flushPromises()
  return wrapper
}

describe('SampleDataCard', () => {
  beforeEach(() => vi.restoreAllMocks())

  it('stays hidden without sample data', async () => {
    expect((await mountCard(0)).find('section').exists()).toBe(false)
  })

  it('removes the samples after a confirmation and tells which ones are kept', async () => {
    const remove = vi.spyOn(api, 'removeSampleData').mockResolvedValue({ removed: 4, kept: 1 })
    const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValue(true)
    const wrapper = await mountCard(5)

    await wrapper.get('button').trigger('click')
    expect(remove).not.toHaveBeenCalled()

    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(confirm).toHaveBeenLastCalledWith('Remove 5 sample items? Items you changed are kept.')
    expect(wrapper.get('[role="status"]').text()).toContain('4 sample items moved to the archives.')
    expect(wrapper.get('[role="status"]').text()).toContain('1 sample item kept')
    expect(wrapper.find('button').exists()).toBe(false)
  })

  it('keeps the button after a failure', async () => {
    vi.spyOn(api, 'removeSampleData').mockRejectedValue(new Error('Unavailable'))
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    const wrapper = await mountCard(2)
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('Unavailable')
    expect(wrapper.get('button').attributes('disabled')).toBeUndefined()
  })
})
