import { flushPromises, mount } from '@vue/test-utils'
import { chooseField } from '@/test/selectField'
import { describe, expect, it } from 'vitest'
import type { OrganizationField } from '@/lib/api'
import FieldCell from './FieldCell.vue'

const field = (type: string, extra: Partial<OrganizationField> = {}): OrganizationField => ({
  id: 'f1',
  listId: 'l1',
  name: 'Budget',
  type,
  version: 1,
  ...extra,
})

describe('FieldCell', () => {
  it('saisit un montant en euros et le convertit en centimes', async () => {
    const wrapper = mount(FieldCell, {
      props: { field: field('amount'), value: undefined, itemLabel: 'Peinture' },
    })
    await wrapper.get('[aria-label="Budget de Peinture : . Modifier"]').trigger('click')
    const input = wrapper.get('input[aria-label="Budget de Peinture"]')
    await input.setValue('1 250,5')
    await input.trigger('keydown', { key: 'Enter' })
    expect(wrapper.emitted('change')![0]).toEqual([{ type: 'amount', amount: 125050 }])
  })

  it('refuse une saisie incompréhensible sans rien enregistrer', async () => {
    const wrapper = mount(FieldCell, {
      props: { field: field('number'), value: undefined, itemLabel: 'Peinture' },
    })
    await wrapper.get('[aria-label="Budget de Peinture : . Modifier"]').trigger('click')
    const input = wrapper.get('input[aria-label="Budget de Peinture"]')
    await input.setValue('beaucoup')
    await input.trigger('keydown', { key: 'Enter' })
    expect(wrapper.emitted('change')).toBeUndefined()
    expect(wrapper.emitted('invalid')![0]![0]).toContain('Budget')
  })

  it('vide une valeur texte en effaçant la saisie', async () => {
    const wrapper = mount(FieldCell, {
      props: {
        field: field('text'),
        value: { type: 'text', text: 'Bois' },
        itemLabel: 'Peinture',
      },
    })
    await wrapper.get('[aria-label^="Budget de Peinture : Bois"]').trigger('click')
    const input = wrapper.get('input[aria-label="Budget de Peinture"]')
    await input.setValue('')
    await input.trigger('keydown', { key: 'Enter' })
    expect(wrapper.emitted('change')![0]).toEqual([null])
  })

  it('coche, choisit et date', async () => {
    const checkbox = mount(FieldCell, {
      props: { field: field('checkbox'), value: undefined, itemLabel: 'X' },
    })
    await checkbox.get('input[type="checkbox"]').setValue(true)
    expect(checkbox.emitted('change')![0]).toEqual([{ type: 'checkbox', checkbox: true }])
    await checkbox.get('input[type="checkbox"]').setValue(false)
    expect(checkbox.emitted('change')![1]).toEqual([null])

    const select = mount(FieldCell, {
      props: {
        field: field('select', { options: ['Basse', 'Haute'] }),
        value: undefined,
        itemLabel: 'X',
      },
    })
    await chooseField(select, 'Budget de X', 'Haute')
    expect(select.emitted('change')![0]).toEqual([{ type: 'select', option: 'Haute' }])

    const date = mount(FieldCell, {
      props: { field: field('date'), value: undefined, itemLabel: 'X' },
    })
    await date.get('input').setValue('02/11/2026')
    await date.get('input').trigger('keydown.enter')
    expect(date.emitted('change')![0]).toEqual([{ type: 'date', date: '2026-11-02T00:00:00Z' }])
  })

  it('affiche et modifie une priorité standard avec son indicateur coloré', async () => {
    const wrapper = mount(FieldCell, {
      props: {
        field: field('select', {
          name: 'Priorité',
          provenance: 'standard:priority',
          options: ['Urgente', 'Haute', 'Normale', 'Basse'],
        }),
        value: { type: 'select', option: 'Urgente' },
        itemLabel: 'Réparer',
      },
    })

    expect(wrapper.text()).toContain('Urgente')
    expect(wrapper.find('svg').exists()).toBe(true)
    await chooseField(wrapper, 'Priorité de Réparer', 'Haute')
    expect(wrapper.emitted('change')![0]).toEqual([{ type: 'select', option: 'Haute' }])
  })

  it('sélectionne plusieurs valeurs et permet de les retirer', async () => {
    const wrapper = mount(FieldCell, {
      props: {
        field: field('multi-select', { options: ['Bois', 'Métal'] }),
        value: { type: 'multi-select', options: ['Bois'] },
        itemLabel: 'Porte',
      },
      attachTo: document.body,
    })
    await wrapper.get('button[aria-label="Budget de Porte"]').trigger('click')
    await flushPromises()
    const choices = [...document.querySelectorAll<HTMLButtonElement>('[role="checkbox"]')]
    const metal = choices.find((choice) => choice.textContent?.includes('Métal'))
    if (!metal) throw new Error('Option absente')
    metal.click()
    expect(wrapper.emitted('change')?.at(-1)).toEqual([
      { type: 'multi-select', options: ['Bois', 'Métal'] },
    ])
    await wrapper.setProps({ value: { type: 'multi-select', options: ['Bois', 'Métal'] } })
    metal.click()
    expect(wrapper.emitted('change')?.at(-1)).toEqual([{ type: 'multi-select', options: ['Bois'] }])
    wrapper.unmount()
  })

  it('reste en lecture seule pour un élément lié à une ressource', () => {
    const wrapper = mount(FieldCell, {
      props: { field: field('checkbox'), value: undefined, itemLabel: 'X', readonly: true },
    })
    expect(wrapper.get('input').attributes('disabled')).toBeDefined()
  })
})
