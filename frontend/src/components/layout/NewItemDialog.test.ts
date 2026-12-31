import { flushPromises, mount } from '@vue/test-utils'
import { chooseField } from '@/test/selectField'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { ItemTemplate, OrganizationList } from '@/lib/api'

const mocks = vi.hoisted(() => ({ listOrganizationFields: vi.fn() }))
vi.mock('@/lib/api', () => ({ api: mocks }))
const NewItemDialog = (await import('./NewItemDialog.vue')).default

const list = (statuses: string[]) =>
  ({
    id: 'l1',
    name: 'Chantier',
    statuses: statuses.map((name) => ({ id: name, name, color: '', group: 'active' })),
  }) as unknown as OrganizationList
const template: ItemTemplate = {
  id: 't1',
  name: 'Visite de chantier',
  itemType: 'Bug',
  description: 'À préparer',
  body: '',
  defaultStatus: 'en cours',
  fields: [{ name: 'Priorité', type: 'select', order: 0, options: [] }],
  relations: [],
  provenance: 'personal',
  version: 2,
}

const mountDialog = (statuses = ['À faire', 'En cours']) =>
  mount(NewItemDialog, {
    props: {
      open: true,
      lists: [list(statuses)],
      listId: 'l1',
      types: ['task', 'Bug'],
      templates: [template],
    },
    attachTo: document.body,
  })

beforeEach(() => {
  mocks.listOrganizationFields.mockReset()
  mocks.listOrganizationFields.mockResolvedValue([])
  document.body.innerHTML = ''
})

describe('NewItemDialog avec modèles', () => {
  it('préremplit titre, type, description et statut depuis le modèle, avec un aperçu', async () => {
    const wrapper = mountDialog()
    await chooseField(wrapper, 'Modèle', 't1')
    await flushPromises()
    const title = document.body.querySelector<HTMLInputElement>('input[required]')!
    expect(title.value).toBe('Visite de chantier')
    const preview = document.body.querySelector('[aria-label="Aperçu du modèle"]')!
    expect(preview.textContent).toContain('statut En cours')
    expect(preview.textContent).toContain('À préparer')
    expect(preview.textContent).toContain('absent de la liste')
    document.body.querySelector('form')!.dispatchEvent(new Event('submit'))
    expect(wrapper.emitted('submit')![0]![0]).toEqual({
      listId: 'l1',
      type: 'Bug',
      title: 'Visite de chantier',
      description: 'À préparer',
      status: 'En cours',
    })
    wrapper.unmount()
  })

  it('signale un statut du modèle inconnu de la liste et ne l’applique pas', async () => {
    const wrapper = mountDialog(['À faire'])
    await chooseField(wrapper, 'Modèle', 't1')
    await flushPromises()
    expect(document.body.textContent).toContain('n’existe pas dans cette liste')
    document.body.querySelector('form')!.dispatchEvent(new Event('submit'))
    expect(wrapper.emitted('submit')![0]![0]).not.toHaveProperty('status')
    wrapper.unmount()
  })

  it('garde un titre déjà saisi quand on choisit un modèle', async () => {
    const wrapper = mountDialog()
    const title = document.body.querySelector<HTMLInputElement>('input[required]')!
    title.value = 'Mon titre'
    title.dispatchEvent(new Event('input', { bubbles: true }))
    await chooseField(wrapper, 'Modèle', 't1')
    await flushPromises()
    expect(title.value).toBe('Mon titre')
    wrapper.unmount()
  })
})
