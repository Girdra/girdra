import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { GirdraNotification } from '@/types/api'

const mocks = vi.hoisted(() => ({ getOrganizationItem: vi.fn() }))
vi.mock('@/lib/api', () => ({
  ApiError: class ApiError extends Error {
    constructor(
      message: string,
      readonly status: number,
    ) {
      super(message)
    }
  },
  api: mocks,
}))
vi.mock('@/composables/useTaskTypes', () => ({
  useTaskTypes: () => ({ all: { value: [] }, load: () => Promise.resolve() }),
}))
const { ApiError } = await import('@/lib/api')
const InboxRow = (await import('./InboxRow.vue')).default
const InboxItemPane = (await import('./InboxItemPane.vue')).default

const notice = (extra: Partial<GirdraNotification> = {}): GirdraNotification => ({
  id: 'n1',
  type: 'comment.reply',
  severity: 'info',
  title: 'Marie a répondu',
  body: 'Merci, je passe jeudi',
  itemId: 'i1',
  createdAt: new Date().toISOString(),
  context: { itemTitle: 'Détecteur de fumée' },
  ...extra,
})
const stubs = { RouterLink: { template: '<a><slot /></a>' } }

beforeEach(() => mocks.getOrganizationItem.mockReset())

describe('InboxRow', () => {
  it('met une notification non lue en gras avec sa pastille, son événement et son contexte', () => {
    const wrapper = mount(InboxRow, {
      props: { notification: notice(), tab: 'primary', selected: false },
    })
    const row = wrapper.get('li')
    expect(row.attributes('data-unread')).toBe('true')
    expect(wrapper.get('.font-semibold').text()).toBe('Marie a répondu')
    expect(wrapper.text()).toContain('Réponse')
    expect(wrapper.text()).toContain('Détecteur de fumée')
    expect(wrapper.text()).toContain('Non lue')
  })

  it('n’est plus en gras une fois lue et propose de la marquer non lue', async () => {
    const wrapper = mount(InboxRow, {
      props: { notification: notice({ readAt: 'x' }), tab: 'primary', selected: true },
    })
    expect(wrapper.get('li').attributes('data-unread')).toBe('false')
    expect(wrapper.find('.font-semibold').exists()).toBe(false)
    await wrapper.get('button[aria-label^="Marquer comme non lue"]').trigger('click')
    expect(wrapper.emitted('toggleRead')).toHaveLength(1)
    expect(wrapper.get('[data-inbox-open]').attributes('aria-current')).toBe('true')
  })

  it('efface depuis l’Inbox et restaure depuis l’onglet Effacé', async () => {
    const primary = mount(InboxRow, {
      props: { notification: notice(), tab: 'primary', selected: false },
    })
    await primary.get('button[aria-label^="Effacer"]').trigger('click')
    expect(primary.emitted('archive')).toHaveLength(1)
    expect(primary.find('button[aria-label^="Restaurer"]').exists()).toBe(false)
    const cleared = mount(InboxRow, {
      props: { notification: notice(), tab: 'cleared', selected: false },
    })
    await cleared.get('button[aria-label^="Restaurer"]').trigger('click')
    expect(cleared.emitted('restore')).toHaveLength(1)
    expect(cleared.find('button[aria-label^="Effacer"]').exists()).toBe(false)
  })

  it('ouvre au clic sur le corps de la notification', async () => {
    const wrapper = mount(InboxRow, {
      props: { notification: notice(), tab: 'primary', selected: false },
    })
    await wrapper.get('[data-inbox-open]').trigger('click')
    expect(wrapper.emitted('open')).toHaveLength(1)
  })

  it('ouvre le menu de notification au clic droit sur la ligne', async () => {
    const wrapper = mount(InboxRow, {
      props: { notification: notice(), tab: 'primary', selected: false },
      attachTo: document.body,
    })
    wrapper.get('li').element.dispatchEvent(
      new MouseEvent('contextmenu', {
        bubbles: true,
        cancelable: true,
        clientX: 20,
        clientY: 20,
      }),
    )
    await flushPromises()
    expect(document.body.textContent).toContain('Marquer comme lue')
    expect(document.body.textContent).toContain('Effacer')
    wrapper.unmount()
    document.body.innerHTML = ''
  })
})

describe('InboxItemPane', () => {
  it('lit l’élément à l’affichage sans le copier dans la notification', async () => {
    mocks.getOrganizationItem.mockResolvedValue({
      id: 'i1',
      listId: 'l1',
      type: 'task',
      title: 'Détecteur de fumée',
      description: 'Changer la pile',
      status: 'En cours',
      order: 1,
      version: 1,
    })
    const wrapper = mount(InboxItemPane, { props: { notification: notice() }, global: { stubs } })
    await flushPromises()
    expect(mocks.getOrganizationItem).toHaveBeenCalledWith('i1')
    const article = wrapper.get('article')
    expect(article.text()).toContain('Détecteur de fumée')
    expect(article.text()).toContain('Changer la pile')
    expect(wrapper.text()).toContain('Ouvrir l’élément')
  })

  it('dit qu’un élément archivé ou supprimé est introuvable, sans masquer la notification', async () => {
    mocks.getOrganizationItem.mockRejectedValueOnce(new ApiError('absent', 404))
    const wrapper = mount(InboxItemPane, { props: { notification: notice() }, global: { stubs } })
    await flushPromises()
    expect(wrapper.text()).toContain('Élément introuvable')
    expect(wrapper.text()).toContain('Marie a répondu')
    expect(wrapper.text()).toContain('Merci, je passe jeudi')
  })

  it('propose de réessayer quand le chargement échoue', async () => {
    mocks.getOrganizationItem.mockRejectedValueOnce(new Error('offline'))
    const wrapper = mount(InboxItemPane, { props: { notification: notice() }, global: { stubs } })
    await flushPromises()
    expect(wrapper.text()).toContain('Impossible de charger l’élément')
    mocks.getOrganizationItem.mockResolvedValue({ id: 'i1', listId: 'l1', title: 'T', status: '' })
    await wrapper
      .findAll('button')
      .find((b) => b.text() === 'Réessayer')!
      .trigger('click')
    await flushPromises()
    expect(wrapper.find('article').exists()).toBe(true)
  })

  it('sans élément lié, montre seulement la notification', async () => {
    const wrapper = mount(InboxItemPane, {
      props: { notification: notice({ itemId: '', route: '/listes?listId=tasks' }) },
      global: { stubs },
    })
    await flushPromises()
    expect(mocks.getOrganizationItem).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('Merci, je passe jeudi')
  })

  it('se ferme depuis son bouton', async () => {
    mocks.getOrganizationItem.mockResolvedValue({ id: 'i1', listId: 'l1', title: 'T', status: '' })
    const wrapper = mount(InboxItemPane, { props: { notification: notice() }, global: { stubs } })
    await wrapper.get('button[aria-label="Fermer le volet"]').trigger('click')
    expect(wrapper.emitted('close')).toHaveLength(1)
  })
})
