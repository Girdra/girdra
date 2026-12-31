import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import SelectField from '@/components/ds/SelectField.vue'
import { resetTaskTypesForTests } from '@/composables/useTaskTypes'
import type { TaskType } from '@/lib/api'
import TaskTypesView from './TaskTypesView.vue'

const mocks = vi.hoisted(() => ({
  listTaskTypes: vi.fn(),
  createTaskType: vi.fn(),
  saveTaskType: vi.fn(),
  archiveTaskType: vi.fn(),
  replaceBaseTaskType: vi.fn(),
  retireTaskType: vi.fn(),
  restoreTaskType: vi.fn(),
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

const type = (name: string, order: number, extra: Partial<TaskType> = {}): TaskType => ({
  id: name,
  name,
  singularName: name,
  pluralName: `${name}s`,
  icon: 'bug',
  color: 'red',
  description: '',
  order,
  statuses: [],
  fields: [],
  defaultForLists: false,
  active: true,
  version: 1,
  ...extra,
})

const settle = async () => {
  await flushPromises()
  await new Promise((resolve) => setTimeout(resolve, 20))
}
const mountView = async () => {
  const wrapper = mount(TaskTypesView, {
    attachTo: document.body,
    global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
  })
  await settle()
  return wrapper
}
const dialog = () => document.body.querySelector('[role="dialog"]')

beforeEach(() => {
  resetTaskTypesForTests()
  for (const mock of Object.values(mocks)) mock.mockReset()
})
afterEach(() => {
  document.body.innerHTML = ''
})

describe('Paramètres › Types de tâches', () => {
  it('liste les types dans l’ordre avec leur résumé', async () => {
    mocks.listTaskTypes.mockResolvedValue([
      type('Bug', 2, {
        description: 'Un défaut',
        statuses: ['En cours'],
        fields: ['Sévérité'],
        defaultForLists: true,
      }),
      type('Tâche', 1),
    ])
    const wrapper = await mountView()
    const rows = wrapper.findAll('ul[aria-label="Types de tâches"] > li')
    expect(rows.map((row) => row.get('p').text().split(' ')[0])).toEqual(['Tâche', 'Bug'])
    expect(rows[1]!.text()).toContain('par défaut')
    expect(rows[1]!.text()).toContain('statut En cours')
    expect(rows[1]!.text()).toContain('1 champ')
    wrapper.unmount()
  })

  it('reste affichable quand l’API renvoie des tableaux absents', async () => {
    mocks.listTaskTypes.mockResolvedValue([
      type('Bug', 1, {
        statuses: null as unknown as string[],
        fields: null as unknown as string[],
      }),
    ])
    const wrapper = await mountView()
    expect(wrapper.get('ul[aria-label="Types de tâches"]').text()).toContain('Bug')
    wrapper.unmount()
  })

  it('propose les types courants quand rien n’est configuré', async () => {
    mocks.listTaskTypes.mockResolvedValue([])
    mocks.createTaskType.mockImplementation(async (input) => type(input.name, input.order ?? 1))
    const wrapper = await mountView()
    expect(wrapper.text()).toContain('Aucun type de tâche')
    // Le texte ne doit pas annoncer un nombre différent des quatre types proposés.
    expect(wrapper.text()).not.toContain('trois types')
    await wrapper
      .findAll('button')
      .find((button) => button.text().includes('Ajouter Tâche, Bug, User Story et Idée'))!
      .trigger('click')
    await settle()
    expect(mocks.createTaskType).toHaveBeenCalledTimes(4)
    expect(wrapper.findAll('ul[aria-label="Types de tâches"] > li')).toHaveLength(4)
    wrapper.unmount()
  })

  it('crée un type depuis la fenêtre, avec aperçu', async () => {
    mocks.listTaskTypes.mockResolvedValue([type('Tâche', 1)])
    mocks.createTaskType.mockImplementation(async (input) => type(input.name, 2, input))
    const wrapper = await mountView()
    await wrapper
      .findAll('button')
      .find((button) => button.text().includes('Nouveau type'))!
      .trigger('click')
    await settle()
    const name = dialog()!.querySelector('input[maxlength="60"]') as HTMLInputElement
    name.value = 'Jalon'
    name.dispatchEvent(new Event('input', { bubbles: true }))
    await settle()
    expect(dialog()!.textContent).toContain('Aperçu')
    expect(dialog()!.querySelector('[aria-live="polite"]')!.textContent).toContain('Jalon')
    ;(dialog()!.querySelector('button[aria-label="Jalon"]') as HTMLButtonElement).click()
    ;(dialog()!.querySelector('input[type="radio"][value="green"]') as HTMLInputElement).click()
    await settle()
    ;(dialog()!.querySelector('form') as HTMLFormElement).dispatchEvent(
      new Event('submit', { cancelable: true }),
    )
    await settle()
    expect(mocks.createTaskType).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'Jalon',
        singularName: 'Jalon',
        pluralName: 'Jalon',
        icon: 'rocket',
        color: 'green',
        defaultForLists: false,
        active: true,
      }),
    )
    expect(wrapper.text()).toContain('Jalon')
    expect(dialog()).toBeNull()
    wrapper.unmount()
  })

  it('modifie un type avec ses valeurs actuelles préremplies', async () => {
    mocks.listTaskTypes.mockResolvedValue([
      type('Bug', 1, {
        pluralName: 'Défauts',
        statuses: ['En cours'],
        fields: ['Sévérité', 'Navigateur'],
      }),
    ])
    mocks.saveTaskType.mockImplementation(async (current, changes) => ({
      ...current,
      ...changes,
      version: 2,
    }))
    const wrapper = await mountView()
    await wrapper.get('button[aria-label="Modifier Bug"]').trigger('click')
    await settle()
    const field = (label: string) =>
      [...dialog()!.querySelectorAll('label')]
        .find((entry) => entry.textContent?.includes(label))!
        .querySelector('input,textarea') as HTMLInputElement
    expect(field('Nom au pluriel').value).toBe('Défauts')
    expect(field('Statut par défaut').value).toBe('En cours')
    expect(field('Champs associés').value).toBe('Sévérité, Navigateur')
    field('Description').value = 'Un défaut à corriger'
    field('Description').dispatchEvent(new Event('input', { bubbles: true }))
    ;(dialog()!.querySelector('form') as HTMLFormElement).dispatchEvent(
      new Event('submit', { cancelable: true }),
    )
    await settle()
    expect(mocks.saveTaskType).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'Bug' }),
      expect.objectContaining({
        name: 'Bug',
        description: 'Un défaut à corriger',
        fields: ['Sévérité', 'Navigateur'],
        statuses: ['En cours'],
      }),
    )
    wrapper.unmount()
  })

  it('transfère un type vers une cible puis le restaure depuis les types archivés', async () => {
    const source = type('Bug', 1, { defaultForLists: true })
    const target = type('Tâche', 2)
    const retiredSource = type('Bug', 1, {
      archivedAt: '2026-10-01T00:00:00Z',
      version: 2,
      defaultForLists: false,
    })
    mocks.listTaskTypes
      .mockResolvedValueOnce([source, target])
      .mockResolvedValueOnce([retiredSource, { ...target, defaultForLists: true, version: 2 }])
    mocks.retireTaskType.mockResolvedValue(retiredSource)
    mocks.restoreTaskType.mockResolvedValue(type('Bug', 1, { version: 3, defaultForLists: false }))
    const wrapper = await mountView()
    await wrapper.get('button[aria-label="Retirer Bug"]').trigger('click')
    await settle()
    const replacement = wrapper
      .findAllComponents(SelectField)
      .find((field) => field.props('ariaLabel') === 'Type de remplacement')!
    expect(replacement.props('options')).toContainEqual({ value: 'Tâche', label: 'Tâche' })
    replacement.vm.$emit('update:modelValue', 'Tâche')
    await settle()
    ;[...document.body.querySelectorAll('button')]
      .find((button) => button.textContent?.includes('Transférer et retirer'))!
      .click()
    await settle()
    expect(mocks.retireTaskType).toHaveBeenCalledWith(source, 'Tâche')
    expect(wrapper.get('ul[aria-label="Types de tâches"]').text()).toContain('Tâche')
    expect(wrapper.get('ul[aria-label="Types de tâches"]').text()).not.toContain('Bug')
    await wrapper
      .findAll('button')
      .find((button) => button.text().includes('Afficher les types archivés'))!
      .trigger('click')
    await wrapper.get('button[aria-label="Restaurer Bug"]').trigger('click')
    await settle()
    expect(wrapper.findAll('ul[aria-label="Types de tâches"] > li')).toHaveLength(2)
    wrapper.unmount()
  })

  it('mappe la valeur de base task vers un type configuré', async () => {
    const target = type('Bug', 1)
    const mappedTarget = { ...target, defaultForLists: true, version: 2 }
    mocks.listTaskTypes.mockResolvedValueOnce([target]).mockResolvedValueOnce([mappedTarget])
    mocks.replaceBaseTaskType.mockResolvedValue(mappedTarget)
    const wrapper = await mountView()

    await wrapper
      .findAll('button')
      .find((button) => button.text().includes('Mapper vers un type configuré'))!
      .trigger('click')
    await settle()
    expect(dialog()!.textContent).toContain('Mapper la valeur de base « task »')
    const replacement = wrapper
      .findAllComponents(SelectField)
      .find((field) => field.props('ariaLabel') === 'Type de remplacement')!
    expect(replacement.props('options')).toContainEqual({ value: 'Bug', label: 'Bug' })
    replacement.vm.$emit('update:modelValue', 'Bug')
    await settle()
    ;[...document.body.querySelectorAll('button')]
      .find((button) => button.textContent?.includes('Mapper et remplacer'))!
      .click()
    await settle()

    expect(mocks.replaceBaseTaskType).toHaveBeenCalledWith(target)
    expect(wrapper.get('ul[aria-label="Types de tâches"]').text()).toContain('par défaut')
    wrapper.unmount()
  })

  it('désactive Monter en tête et Descendre en queue', async () => {
    mocks.listTaskTypes.mockResolvedValue([type('A', 1), type('B', 2)])
    const wrapper = await mountView()
    expect(wrapper.get('button[aria-label="Monter A"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('button[aria-label="Descendre B"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('button[aria-label="Descendre A"]').attributes('disabled')).toBeUndefined()
    wrapper.unmount()
  })

  it('signale un chargement impossible avec un moyen de réessayer', async () => {
    mocks.listTaskTypes
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce([type('Bug', 1)])
    const wrapper = await mountView()
    expect(wrapper.get('[role="alert"]').text()).toContain('Impossible de charger')
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'Réessayer')!
      .trigger('click')
    await settle()
    expect(wrapper.text()).toContain('Bug')
    wrapper.unmount()
  })

  it('tronque un nom très long sans déborder', async () => {
    const long = 'Intervention technique '.repeat(10).trim()
    mocks.listTaskTypes.mockResolvedValue([type(long, 1)])
    const wrapper = await mountView()
    const title = wrapper.get('ul[aria-label="Types de tâches"] p.truncate')
    expect(title.attributes('title')).toBe(long)
    wrapper.unmount()
  })
})
