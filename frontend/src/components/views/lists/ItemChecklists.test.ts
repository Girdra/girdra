import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import type { Checklist } from '@/lib/api'
import ItemChecklists from './ItemChecklists.vue'

const initial = (): Checklist[] => [
  {
    id: 'c1',
    name: 'Chaudière',
    entries: [
      { id: 'e1', text: 'Purger', checked: true },
      { id: 'e2', text: 'Filtre', checked: false },
    ],
  },
]

const mountChecklists = (checklists = initial(), props: Record<string, unknown> = {}) =>
  mount(ItemChecklists, {
    props: {
      modelValue: checklists,
      'onUpdate:modelValue': (value: Checklist[]) => wrapper.setProps({ modelValue: value }),
      ...props,
    },
  })
let wrapper: ReturnType<typeof mountChecklists>

const last = () => wrapper.emitted('update:modelValue')!.at(-1)![0] as Checklist[]

describe('ItemChecklists', () => {
  it('affiche la progression et ajoute une ligne avec Entrée', async () => {
    wrapper = mountChecklists()
    expect(wrapper.text()).toContain('1/2')
    const input = wrapper.get('input[aria-label="Nouvelle ligne de Chaudière"]')
    await input.setValue('Joint')
    await input.trigger('keydown', { key: 'Enter' })
    expect(last()[0]!.entries.map((entry) => entry.text)).toEqual(['Purger', 'Filtre', 'Joint'])
    expect(last()[0]!.entries[2]!.id).not.toBe('')
    expect(wrapper.text()).toContain('1/3')
  })

  it('réordonne avec Alt+↓ et les boutons', async () => {
    wrapper = mountChecklists()
    await wrapper.get('input[aria-label="Ligne Purger"]').trigger('keydown', {
      key: 'ArrowDown',
      altKey: true,
    })
    expect(last()[0]!.entries.map((entry) => entry.id)).toEqual(['e2', 'e1'])
    await wrapper.get('button[aria-label="Descendre Filtre"]').trigger('click')
    expect(last()[0]!.entries.map((entry) => entry.id)).toEqual(['e1', 'e2'])
  })

  it('retire la ligne convertie uniquement après confirmation de création', async () => {
    const convertToSubitem = async () => true
    wrapper = mountChecklists(initial(), { convertToSubitem })
    await wrapper.get('button[aria-label="Convertir Filtre en sous-élément"]').trigger('click')
    expect(last()[0]!.entries.map((entry) => entry.id)).toEqual(['e1'])
  })

  it('conserve la ligne si la création du sous-élément échoue', async () => {
    const convertToSubitem = async () => false
    wrapper = mountChecklists(initial(), { convertToSubitem })
    await wrapper.get('button[aria-label="Convertir Filtre en sous-élément"]').trigger('click')
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    expect(
      (wrapper.get('input[aria-label="Ligne Filtre"]').element as HTMLInputElement).value,
    ).toBe('Filtre')
  })

  it('ajoute une checklist nommée', async () => {
    wrapper = mountChecklists([])
    await wrapper.get('button').trigger('click')
    expect(last()).toHaveLength(1)
    expect(last()[0]!.name).toBe('Checklist')
  })

  it('reste en lecture seule sans contrôle d’édition', () => {
    wrapper = mountChecklists(initial(), { readonly: true })
    expect(wrapper.find('input[aria-label="Nouvelle ligne de Chaudière"]').exists()).toBe(false)
    expect(wrapper.find('button[aria-label="Supprimer Purger"]').exists()).toBe(false)
  })

  it('ne propose ni case ni conversion dans un modèle', () => {
    wrapper = mountChecklists(initial(), {
      template: true,
      convertToSubitem: async () => true,
    })
    expect(wrapper.find('[aria-label="Cocher Purger"]').exists()).toBe(false)
    expect(wrapper.find('button[aria-label="Convertir Purger en sous-élément"]').exists()).toBe(
      false,
    )
  })
})
