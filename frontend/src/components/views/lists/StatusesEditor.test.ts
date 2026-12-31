import { flushPromises, mount } from '@vue/test-utils'
import { chooseField, fieldBy } from '@/test/selectField'
import { describe, expect, it } from 'vitest'
import type { ListStatus } from '@/lib/api'
import StatusesEditor from './StatusesEditor.vue'

const statuses: ListStatus[] = [
  { id: '1', name: 'À faire', color: 'gray', group: 'active' },
  { id: '2', name: 'Terminé', color: 'green', group: 'done' },
]

describe('StatusesEditor', () => {
  it('n’enregistre rien tant que rien n’a changé', () => {
    const wrapper = mount(StatusesEditor, { props: { statuses } })
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeDefined()
  })

  it('renomme, réordonne, ajoute puis enregistre en gardant les identifiants', async () => {
    const wrapper = mount(StatusesEditor, { props: { statuses } })
    await wrapper.get('input[aria-label="Nom du statut 1"]').setValue('Idée')
    await wrapper.get('button[aria-label="Descendre Idée"]').trigger('click')
    await wrapper
      .findAll('button')
      .find((b) => b.text().includes('Ajouter un statut'))!
      .trigger('click')
    await wrapper.get('form').trigger('submit')
    const [saved] = wrapper.emitted('save')![0] as [Array<Record<string, unknown>>]
    expect(saved).toHaveLength(3)
    expect(saved.map((s) => s.name)).toEqual(['Terminé', 'Idée', 'Statut 3'])
    expect(saved[1]).toMatchObject({ id: '1', color: 'gray' })
    expect(saved[2]).not.toHaveProperty('id')
  })

  it('refuse un nom vide, un doublon et l’absence de statut actif', async () => {
    const wrapper = mount(StatusesEditor, { props: { statuses } })
    await wrapper.get('input[aria-label="Nom du statut 1"]').setValue(' ')
    expect(wrapper.get('[role="alert"]').text()).toContain('nom')
    await wrapper.get('input[aria-label="Nom du statut 1"]').setValue('terminé')
    expect(wrapper.get('[role="alert"]').text()).toContain('même nom')
    await wrapper.get('input[aria-label="Nom du statut 1"]').setValue('Autre')
    await chooseField(wrapper, 'Sens de Autre', 'done')
    expect(wrapper.get('[role="alert"]').text()).toContain('Actif')
    await wrapper.get('form').trigger('submit')
    expect(wrapper.emitted('save')).toBeUndefined()
  })

  it('propose et applique un jeu enregistré depuis une autre liste', async () => {
    const wrapper = mount(StatusesEditor, {
      attachTo: document.body,
      props: {
        statuses,
        statusSets: [],
        otherStatusSets: [
          {
            listId: 'other',
            listName: 'Projet',
            set: {
              id: 'set-1',
              name: 'Kanban',
              statuses: [
                { id: 'a', name: 'Idée', color: 'gray', group: 'active' },
                { id: 'b', name: 'terminé', color: 'green', group: 'done' },
              ],
            },
          },
        ],
      },
    })
    expect(fieldBy(wrapper, 'Jeu de statuts enregistré').props('options')).toContainEqual({
      value: 'other:set-1',
      label: 'Kanban (Projet)',
    })
    await chooseField(wrapper, 'Jeu de statuts enregistré', 'other:set-1')
    await wrapper
      .findAll('button')
      .find((b) => b.text().includes('Appliquer avec mapping'))!
      .trigger('click')
    await flushPromises()
    // La fenêtre de mapping est rendue dans un portail, hors du composant.
    const apply = [...document.body.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('Appliquer le jeu'),
    )!
    apply.click()
    await flushPromises()
    const [applied, sets, mapping] = wrapper.emitted('save')![0] as [
      Array<Record<string, unknown>>,
      unknown[],
      Record<string, string>,
    ]
    expect(applied.map((s) => s.name)).toEqual(['Idée', 'terminé'])
    // Le jeu d’une autre liste n’est pas recopié dans celle-ci.
    expect(sets).toEqual([])
    // Même nom d’abord, sinon même sens.
    expect(mapping).toEqual({ 'À faire': 'Idée', Terminé: 'terminé' })
    wrapper.unmount()
  })
})
