import { flushPromises, mount } from '@vue/test-utils'
import { chooseField } from '@/test/selectField'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { resetItemTemplatesForTests } from '@/composables/useItemTemplates'
import { resetTaskTypesForTests } from '@/composables/useTaskTypes'
import type { ItemTemplate } from '@/lib/api'
import ItemTemplatesView from './ItemTemplatesView.vue'

const mocks = vi.hoisted(() => ({
  listItemTemplates: vi.fn(),
  createItemTemplate: vi.fn(),
  saveItemTemplate: vi.fn(),
  archiveItemTemplate: vi.fn(),
  restoreItemTemplate: vi.fn(),
  listTaskTypes: vi.fn(),
}))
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

const template = (name: string, extra: Partial<ItemTemplate> = {}): ItemTemplate => ({
  id: name,
  name,
  itemType: 'task',
  description: '',
  body: '',
  defaultStatus: '',
  fields: [],
  relations: [],
  provenance: 'personal',
  version: 1,
  ...extra,
})
const settle = async () => {
  await flushPromises()
  await new Promise((resolve) => setTimeout(resolve, 20))
}
const mountView = async () => {
  const wrapper = mount(ItemTemplatesView, {
    attachTo: document.body,
    global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
  })
  await settle()
  return wrapper
}
const dialog = () => document.body.querySelector('[role="dialog"]')

beforeEach(() => {
  resetItemTemplatesForTests()
  resetTaskTypesForTests()
  for (const mock of Object.values(mocks)) mock.mockReset()
  mocks.listTaskTypes.mockResolvedValue([])
})
afterEach(() => {
  document.body.innerHTML = ''
})

describe('Paramètres › Modèles d’items', () => {
  it('liste les modèles avec leur version et leur origine', async () => {
    mocks.listItemTemplates.mockResolvedValue([
      template('Visite', { version: 3, defaultStatus: 'En cours' }),
    ])
    const wrapper = await mountView()
    const row = wrapper.get('ul[aria-label="Modèles d’items"] > li')
    expect(row.text()).toContain('version 3')
    expect(row.text()).toContain('Personnel')
    expect(row.text()).toContain('statut En cours')
    wrapper.unmount()
  })

  it('explique l’état vide et propose d’en créer un', async () => {
    mocks.listItemTemplates.mockResolvedValue([])
    const wrapper = await mountView()
    expect(wrapper.text()).toContain('Aucun modèle')
    expect(wrapper.text()).toContain('Enregistrer comme modèle')
    wrapper.unmount()
  })

  it('crée un modèle avec un champ à choix', async () => {
    mocks.listItemTemplates.mockResolvedValue([])
    mocks.createItemTemplate.mockImplementation(async (input) => template(input.name, input))
    const wrapper = await mountView()
    await wrapper
      .findAll('button')
      .find((button) => button.text().includes('Nouveau modèle'))!
      .trigger('click')
    await settle()
    const name = dialog()!.querySelector('input[maxlength="120"]') as HTMLInputElement
    name.value = 'Visite'
    name.dispatchEvent(new Event('input', { bubbles: true }))
    ;[...dialog()!.querySelectorAll('button')]
      .find((button) => button.textContent?.includes('Ajouter un champ'))!
      .click()
    await settle()
    const fieldName = dialog()!.querySelector(
      'input[aria-label="Nom du champ 1"]',
    ) as HTMLInputElement
    fieldName.value = 'Priorité'
    fieldName.dispatchEvent(new Event('input', { bubbles: true }))
    await chooseField(wrapper, 'Type du champ 1', 'select')
    await settle()
    const options = dialog()!.querySelector(
      'input[aria-label="Choix du champ 1"]',
    ) as HTMLInputElement
    options.value = 'Haute, Basse'
    options.dispatchEvent(new Event('input', { bubbles: true }))
    ;(dialog()!.querySelector('form') as HTMLFormElement).dispatchEvent(
      new Event('submit', { cancelable: true }),
    )
    await settle()
    expect(mocks.createItemTemplate).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'Visite',
        fields: [{ name: 'Priorité', type: 'select', order: 0, options: ['Haute', 'Basse'] }],
      }),
    )
    expect(dialog()).toBeNull()
    wrapper.unmount()
  })

  it('annonce la version suivante en modifiant un modèle', async () => {
    mocks.listItemTemplates.mockResolvedValue([template('Visite', { version: 2 })])
    const wrapper = await mountView()
    await wrapper.get('button[aria-label="Modifier Visite"]').trigger('click')
    await settle()
    expect(dialog()!.textContent).toContain('crée la version 3')
    wrapper.unmount()
  })

  it('duplique, archive puis restaure', async () => {
    mocks.listItemTemplates.mockResolvedValue([template('Visite')])
    mocks.createItemTemplate.mockImplementation(async (input) => template(input.name))
    mocks.archiveItemTemplate.mockResolvedValue(template('Visite', { archivedAt: 'x', version: 2 }))
    mocks.restoreItemTemplate.mockResolvedValue(template('Visite', { version: 3 }))
    const wrapper = await mountView()
    await wrapper.get('button[aria-label="Dupliquer Visite"]').trigger('click')
    await settle()
    expect(mocks.createItemTemplate).toHaveBeenCalledWith(
      expect.objectContaining({ name: 'Visite (copie)' }),
    )
    expect(wrapper.findAll('ul[aria-label="Modèles d’items"] > li')).toHaveLength(2)
    await wrapper.get('button[aria-label="Archiver Visite"]').trigger('click')
    await settle()
    await wrapper
      .findAll('button')
      .find((button) => button.text().includes('Afficher les modèles archivés'))!
      .trigger('click')
    await wrapper.get('button[aria-label="Restaurer Visite"]').trigger('click')
    await settle()
    expect(wrapper.findAll('ul[aria-label="Modèles d’items"] > li')).toHaveLength(2)
    wrapper.unmount()
  })
})
