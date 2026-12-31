import { describe, expect, it } from 'vitest'
import type { TaskType } from '@/lib/api'
import {
  belongsToType,
  defaultTaskTypeName,
  defaultStatusFor,
  findTaskType,
  typeChoices,
  typeIconComponent,
  typeStyle,
} from './taskTypes'

const type = (name: string, extra: Partial<TaskType> = {}): TaskType => ({
  id: name,
  name,
  singularName: name,
  pluralName: `${name}s`,
  icon: 'bug',
  color: 'red',
  description: '',
  order: 1,
  statuses: [],
  fields: [],
  defaultForLists: false,
  active: true,
  version: 1,
  ...extra,
})

describe('types de tâches', () => {
  const types = [
    type('Bug', { statuses: ['En cours'], fields: ['Sévérité'] }),
    type('Idée', { icon: 'lightbulb', color: 'amber' }),
  ]

  it('retrouve un type sans tenir compte de la casse ni des accents', () => {
    expect(findTaskType(types, 'bug')?.id).toBe('Bug')
    expect(findTaskType(types, ' IDEE ')?.id).toBe('Idée')
    expect(findTaskType(types, 'inconnu')).toBeUndefined()
    expect(findTaskType(types, '')).toBeUndefined()
  })

  it('choisit le type actif par défaut avant le premier type et le repli historique', () => {
    expect(defaultTaskTypeName([type('Bug', { defaultForLists: true }), type('Idée')])).toBe('Bug')
    expect(defaultTaskTypeName([type('Ancien', { active: false }), type('Idée')])).toBe('Idée')
    expect(defaultTaskTypeName([])).toBe('task')
  })

  it('donne le libellé, l’icône et la teinte configurés, ou un repli lisible', () => {
    const style = typeStyle(types, 'bug')
    expect(style).toMatchObject({ label: 'Bug', tone: 'red' })
    expect(style.icon).toBe(typeIconComponent('bug'))
    expect(typeStyle(types, 'libre')).toMatchObject({ label: 'libre', tone: 'slate' })
  })

  it('propose les types actifs puis les noms libres déjà utilisés, sans doublon', () => {
    const archived = type('Ancien', { archivedAt: '2026-01-01T00:00:00Z' })
    expect(typeChoices([...types, archived], ['task', 'bug', 'task', ''])).toEqual([
      'Bug',
      'Idée',
      'task',
    ])
  })

  it('propose le statut par défaut du type seulement s’il existe dans la liste', () => {
    const statuses = [{ name: 'À faire' }, { name: 'En cours' }]
    expect(defaultStatusFor(types, 'Bug', statuses)).toBe('En cours')
    expect(defaultStatusFor(types, 'Bug', [{ name: 'À faire' }])).toBe('')
    expect(defaultStatusFor(types, 'Idée', statuses)).toBe('')
  })

  it('rattache un champ au type par son nom', () => {
    expect(belongsToType(types[0], 'sévérité')).toBe(true)
    expect(belongsToType(types[0], 'Budget')).toBe(false)
    expect(belongsToType(undefined, 'Sévérité')).toBe(false)
  })
})
