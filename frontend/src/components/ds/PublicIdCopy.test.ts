import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import PublicIdCopy from './PublicIdCopy.vue'

afterEach(() => {
  vi.restoreAllMocks()
})

describe('PublicIdCopy', () => {
  it('copies the immutable identifier and confirms it accessibly without bubbling', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText },
    })
    const wrapper = mount(PublicIdCopy, { props: { publicId: 'HS-394' } })
    const parentClick = vi.fn()
    wrapper.element.addEventListener('click', parentClick)

    await wrapper.get('button').trigger('click')

    expect(wrapper.get('button').text()).toBe('HS-394')
    expect(wrapper.get('button').attributes('aria-label')).toBe('Copier l’identifiant HS-394')
    expect(writeText).toHaveBeenCalledWith('HS-394')
    expect(parentClick).not.toHaveBeenCalled()
    expect(wrapper.get('[role="status"]').text()).toBe('Référence HS-394 copiée.')
  })
})
