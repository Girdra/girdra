import { flushPromises, mount } from '@vue/test-utils'
import { chooseField } from '@/test/selectField'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { resetHouseholdMembersForTests } from '@/composables/useHouseholdMembers'
import type { HouseholdMember } from '@/types/api'
import UsersView from './UsersView.vue'

const mocks = vi.hoisted(() => ({
  householdMembers: vi.fn(),
  householdOIDCApplications: vi.fn(),
  inviteHouseholdMember: vi.fn(),
  updateHouseholdMember: vi.fn(),
  revokeHouseholdMember: vi.fn(),
  deleteMemberPasskeys: vi.fn(),
  householdPasswordLink: vi.fn(),
}))
vi.mock('@/lib/api', () => ({
  ApiError: class ApiError extends Error {},
  api: mocks,
}))
vi.mock('@/composables/useAuth', async () => {
  const { computed, ref } = await import('vue')
  return {
    useAuth: () => ({
      user: ref({ email: 'owner@example.com', name: 'Alex', role: 'owner' }),
      isAdmin: computed(() => true),
    }),
  }
})

const member = (overrides: Partial<HouseholdMember>): HouseholdMember => ({
  id: 'm1',
  email: 'camille@example.com',
  name: 'Camille',
  role: 'member',
  status: 'active',
  invitedAt: '2026-11-30T10:00:00Z',
  version: 1,
  ...overrides,
})

const settle = async () => {
  await flushPromises()
  await new Promise((resolve) => setTimeout(resolve, 20))
}
const mounted: { unmount: () => void }[] = []
const mountView = async () => {
  const wrapper = mount(UsersView, {
    attachTo: document.body,
    global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
  })
  mounted.push(wrapper)
  await settle()
  return wrapper
}

beforeEach(() => {
  resetHouseholdMembersForTests()
  for (const mock of Object.values(mocks)) mock.mockReset()
  mocks.householdOIDCApplications.mockResolvedValue([])
})
afterEach(() => {
  for (const wrapper of mounted.splice(0)) wrapper.unmount()
  document.body.innerHTML = ''
})

describe('UsersView', () => {
  it('lists the owner first with avatars, roles and states', async () => {
    mocks.householdMembers.mockResolvedValue([
      member({ id: 'm2', email: 'bob@example.com', name: 'Bob', status: 'invited' }),
      member({
        id: 'o',
        email: 'owner@example.com',
        name: 'Alex',
        role: 'owner',
        picture: 'https://pic/owner',
      }),
      member({}),
    ])
    const wrapper = await mountView()
    const rows = wrapper.findAll('[data-testid="user-entry"]')
    expect(rows.map((row) => row.text().split('\n')[0])).toHaveLength(3)
    expect(rows[0]!.text()).toContain('Propriétaire')
    expect(rows[1]!.text()).toContain('Camille')
    expect(rows[2]!.text()).toContain('Invité')
    expect(rows[1]!.find('[aria-label="Rôle de Camille"]').exists()).toBe(true)
    expect(rows[0]!.find('button').exists()).toBe(false)
  })

  it('invites a member and explains when no e-mail could leave', async () => {
    mocks.householdMembers.mockResolvedValue([])
    mocks.inviteHouseholdMember.mockResolvedValue({
      member: member({ status: 'invited' }),
      mailSent: false,
      mailDetail: 'Aucun serveur d’envoi d’e-mails n’est configuré.',
      link: 'https://girdra.example.com/mot-de-passe#token',
      linkExpiresAt: '2026-12-31T10:00:00Z',
    })
    const wrapper = await mountView()
    await wrapper.find('button').trigger('click')
    await settle()

    const email = document.body.querySelector<HTMLInputElement>('#invite-email')!
    email.value = 'camille@example.com'
    email.dispatchEvent(new Event('input'))
    await settle()
    document.body
      .querySelector<HTMLFormElement>('[role="dialog"] form')!
      .dispatchEvent(new Event('submit'))
    await settle()

    expect(mocks.inviteHouseholdMember).toHaveBeenCalledWith({
      email: 'camille@example.com',
      role: 'member',
    })
    const notice = wrapper.get('[data-testid="password-link"]')
    expect(notice.text()).toContain('https://girdra.example.com/mot-de-passe#token')
    expect(notice.text()).toContain('Aucun serveur d’envoi')

    const writeText = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('navigator', { clipboard: { writeText } })
    await notice
      .findAll('button')
      .find((button) => button.text() === 'Copier le lien')!
      .trigger('click')
    await settle()
    vi.unstubAllGlobals()
    expect(writeText).toHaveBeenCalledWith('https://girdra.example.com/mot-de-passe#token')
    expect(notice.text()).toContain('Lien copié')
    expect(wrapper.text()).toContain('Camille')
  })

  it('makes a new password link for a member', async () => {
    mocks.householdMembers.mockResolvedValue([member({})])
    mocks.householdPasswordLink.mockResolvedValue({
      member: member({}),
      mailSent: false,
      link: 'https://girdra.example.com/mot-de-passe#recovery',
    })
    const wrapper = await mountView()
    const renew = () =>
      wrapper.findAll('button').find((button) => button.text() === 'Nouveau lien')!
    await renew().trigger('click')
    await settle()
    expect(mocks.householdPasswordLink).toHaveBeenCalledWith('m1')
    expect(wrapper.get('[data-testid="password-link"]').text()).toContain('#recovery')

    mocks.householdPasswordLink.mockResolvedValue({
      member: member({}),
      mailSent: true,
      link: 'https://girdra.example.com/mot-de-passe#mailed',
    })
    await renew().trigger('click')
    await settle()
    expect(wrapper.find('[data-testid="password-link"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('Lien envoyé à camille@example.com.')
  })

  it('revokes a member', async () => {
    mocks.householdMembers.mockResolvedValue([member({})])
    mocks.revokeHouseholdMember.mockResolvedValue(
      member({ version: 2, archivedAt: '2026-11-30T12:00:00Z' }),
    )
    const wrapper = await mountView()
    const revoke = wrapper.findAll('button').find((button) => button.text() === 'Retirer l’accès')!
    await revoke.trigger('click')
    await settle()
    expect(mocks.revokeHouseholdMember).toHaveBeenCalledWith('m1', 1)
    expect(wrapper.text()).toContain('Accès retiré')
  })

  it('updates application access for a member explicitly', async () => {
    mocks.householdMembers.mockResolvedValue([member({ apps: [] })])
    mocks.householdOIDCApplications.mockResolvedValue([
      {
        key: 'chores',
        name: 'Chores',
        applicationRoles: ['administrator', 'contributor'],
        roleMappings: { member: 'contributor' },
      },
    ])
    mocks.updateHouseholdMember.mockResolvedValue(member({ apps: ['chores'], version: 2 }))

    const wrapper = await mountView()
    const checkbox = wrapper.find('input[type="checkbox"]')
    expect(checkbox.attributes('aria-label')).toBe('Accès à Chores pour Camille')
    await checkbox.setValue(true)
    await settle()

    expect(mocks.updateHouseholdMember).toHaveBeenCalledWith('m1', {
      role: 'member',
      apps: ['chores'],
      version: 1,
    })
  })

  it('lets the owner revoke every passkey for a member', async () => {
    mocks.householdMembers.mockResolvedValue([member({})])
    mocks.deleteMemberPasskeys.mockResolvedValue({ removed: 2 })
    vi.spyOn(window, 'confirm').mockReturnValue(true)

    const wrapper = await mountView()
    const revoke = wrapper
      .findAll('button')
      .find((button) => button.text() === 'Révoquer les clés')!
    await revoke.trigger('click')
    await settle()

    expect(mocks.deleteMemberPasskeys).toHaveBeenCalledWith('camille@example.com')
    expect(wrapper.text()).toContain('2 clé(s) d’accès révoquée(s) pour Camille.')
  })

  it('sets an explicit application role and shows its source', async () => {
    mocks.householdMembers.mockResolvedValue([
      member({
        apps: ['chores'],
        resolvedApplicationRoles: { chores: { role: 'contributor', origin: 'mapping' } },
      }),
    ])
    mocks.householdOIDCApplications.mockResolvedValue([
      {
        key: 'chores',
        name: 'Chores',
        applicationRoles: ['administrator', 'contributor'],
        roleMappings: { member: 'contributor' },
      },
    ])
    mocks.updateHouseholdMember.mockResolvedValue(
      member({
        apps: ['chores'],
        applicationRoleOverrides: { chores: 'administrator' },
        resolvedApplicationRoles: { chores: { role: 'administrator', origin: 'override' } },
        version: 2,
      }),
    )

    const wrapper = await mountView()
    expect(wrapper.text()).toContain('contributor (correspondance Girdra)')
    await chooseField(wrapper, 'Rôle Chores pour Camille', 'administrator')
    await settle()

    expect(mocks.updateHouseholdMember).toHaveBeenCalledWith('m1', {
      role: 'member',
      apps: ['chores'],
      applicationRoleOverrides: { chores: 'administrator' },
      version: 1,
    })
  })
})
