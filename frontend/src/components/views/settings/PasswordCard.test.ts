import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, api } from '@/lib/api'
import PasswordCard from './PasswordCard.vue'

async function mountCard(configured: boolean) {
  vi.spyOn(api, 'passwordStatus').mockResolvedValue({ configured })
  const wrapper = mount(PasswordCard)
  await flushPromises()
  return wrapper
}

describe('PasswordCard', () => {
  beforeEach(() => vi.restoreAllMocks())

  it('change le mot de passe avec l’actuel', async () => {
    const change = vi.spyOn(api, 'changePassword').mockResolvedValue(undefined)
    const wrapper = await mountCard(true)
    await wrapper.get('#new-password').setValue('a long enough password')
    await wrapper.get('#confirm-password').setValue('a long enough password')
    await wrapper.get('button').trigger('click')
    expect(wrapper.get('[role="alert"]').text()).toContain('mot de passe actuel')
    expect(change).not.toHaveBeenCalled()

    await wrapper.get('#current-password').setValue('the current one')
    await wrapper.get('#confirm-password').trigger('keydown', { key: 'Enter' })
    await flushPromises()
    expect(change).toHaveBeenCalledWith({
      currentPassword: 'the current one',
      newPassword: 'a long enough password',
    })
    expect(wrapper.get('[role="status"]').text()).toContain('autres sessions sont fermées')
    expect(wrapper.get<HTMLInputElement>('#new-password').element.value).toBe('')
  })

  it('définit un premier mot de passe, après une connexion récente', async () => {
    const change = vi
      .spyOn(api, 'changePassword')
      .mockRejectedValueOnce(new ApiError('Interdit', 403))
      .mockResolvedValue(undefined)
    const wrapper = await mountCard(false)
    expect(wrapper.find('#current-password').exists()).toBe(false)
    await wrapper.get('#new-password').setValue('a long enough password')
    await wrapper.get('#confirm-password').setValue('a long enough password')
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('reconnectez-vous')

    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(change).toHaveBeenLastCalledWith({ newPassword: 'a long enough password' })
    expect(wrapper.find('#current-password').exists()).toBe(true)
  })

  it('montre le refus du serveur', async () => {
    vi.spyOn(api, 'changePassword').mockRejectedValue(
      new ApiError('Le mot de passe actuel est incorrect.', 422),
    )
    const wrapper = await mountCard(true)
    await wrapper.get('#current-password').setValue('wrong')
    await wrapper.get('#new-password').setValue('a long enough password')
    await wrapper.get('#confirm-password').setValue('a long enough password')
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('actuel est incorrect')
  })
})
