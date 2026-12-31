import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'

const mocks = vi.hoisted(() => ({
  appPreferences: vi.fn(),
  updateAppPreferences: vi.fn(),
  listOrganizationLists: vi.fn(),
  listOrganizationSpaces: vi.fn(),
  listOrganizationFolders: vi.fn(),
  calendarFeed: vi.fn(),
  updateCalendarFeed: vi.fn(),
  rotateCalendarToken: vi.fn(),
  revokeCalendarToken: vi.fn(),
}))
vi.mock('@/lib/api', () => ({ ApiError: class ApiError extends Error {}, api: mocks }))

const { resetAppPinsForTest } = await import('@/composables/useAppPins')
const CalendarAppView = (await import('./CalendarAppView.vue')).default

const feed = {
  version: 1,
  listIds: ['disparue'],
  allDayReminder: 'day-before-9h',
  timedReminder: '30m',
  active: false,
  refreshInterval: 'PT1H',
}

async function mountView() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/apps/calendrier', component: CalendarAppView },
      { path: '/:pathMatch(.*)*', component: { template: '<div />' } },
    ],
  })
  await router.push('/apps/calendrier')
  const wrapper = mount(
    { template: '<RouterView />' },
    { global: { plugins: [router], stubs: { RouterLink: false } }, attachTo: document.body },
  )
  await flushPromises()
  return wrapper
}

describe('CalendarAppView', () => {
  beforeEach(() => {
    resetAppPinsForTest()
    mocks.appPreferences.mockReset().mockResolvedValue({ version: 1, pinned: [] })
    mocks.listOrganizationLists
      .mockReset()
      .mockResolvedValue([
        { id: 'travaux', name: 'Travaux', spaceId: 'maison', order: 1, version: 1 },
      ])
    mocks.listOrganizationSpaces
      .mockReset()
      .mockResolvedValue([{ id: 'maison', name: 'Maison', order: 1, version: 1 }])
    mocks.listOrganizationFolders.mockReset().mockResolvedValue([])
    mocks.calendarFeed.mockReset().mockResolvedValue(feed)
    mocks.updateCalendarFeed
      .mockReset()
      .mockImplementation(async (body) => ({ ...feed, ...body, version: 2 }))
    mocks.rotateCalendarToken.mockReset().mockResolvedValue({
      feed: {
        ...feed,
        version: 2,
        active: true,
        tokenHint: 'abcd',
        tokenCreatedAt: '2026-11-30T20:00:00Z',
      },
      token: 'hcal_secret',
      path: '/api/calendar/hcal_secret.ics',
    })
    mocks.revokeCalendarToken.mockReset()
  })

  it('choisit les listes incluses et enregistre avec la version lue', async () => {
    const wrapper = await mountView()

    expect(wrapper.find('h2').text()).toBe('Calendrier')
    expect(wrapper.find('[data-testid="calendar-inactive"]').exists()).toBe(true)
    const save = wrapper.findAll('button').find((button) => button.text() === 'Enregistrer')!
    expect(save.attributes('disabled')).toBeDefined()

    await wrapper.find('button[aria-label="Travaux"]').trigger('click')
    await save.trigger('click')
    await flushPromises()

    expect(mocks.updateCalendarFeed).toHaveBeenCalledWith({
      version: 1,
      listIds: ['travaux'],
      allDayReminder: 'day-before-9h',
      timedReminder: '30m',
    })
    wrapper.unmount()
  })

  it('affiche l’adresse privée une seule fois, à sa création', async () => {
    const wrapper = await mountView()

    await wrapper
      .findAll('button')
      .find((button) => button.text().includes('Créer l’adresse'))!
      .trigger('click')
    await flushPromises()

    expect(mocks.rotateCalendarToken).toHaveBeenCalledWith(1)
    const url = wrapper.find('[data-testid="calendar-url"]')
    expect(url.text()).toContain(`${window.location.origin}/api/calendar/hcal_secret.ics`)
    expect(url.find('a').attributes('href')).toMatch(/^webcal:\/\//)
    expect(wrapper.text()).toContain('Régénérer l’adresse')
    wrapper.unmount()
  })
})
