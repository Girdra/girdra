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

describe('item types', () => {
  const types = [
    type('Bug', { statuses: ['In progress'], fields: ['Severity'] }),
    type('Idea', { icon: 'lightbulb', color: 'amber' }),
  ]

  it('finds a type whatever the case and the accents', () => {
    expect(findTaskType(types, 'bug')?.id).toBe('Bug')
    expect(findTaskType(types, ' IDEA ')?.id).toBe('Idea')
    expect(findTaskType(types, 'unknown')).toBeUndefined()
    expect(findTaskType(types, '')).toBeUndefined()
  })

  it('chooses the active default type before the first type and the old fallback', () => {
    expect(defaultTaskTypeName([type('Bug', { defaultForLists: true }), type('Idea')])).toBe('Bug')
    expect(defaultTaskTypeName([type('Old', { active: false }), type('Idea')])).toBe('Idea')
    expect(defaultTaskTypeName([])).toBe('task')
  })

  it('gives the configured label, icon and tone, or a readable fallback', () => {
    const style = typeStyle(types, 'bug')
    expect(style).toMatchObject({ label: 'Bug', tone: 'red' })
    expect(style.icon).toBe(typeIconComponent('bug'))
    // the base type keeps a readable name when nobody configured it
    expect(typeStyle([], 'task').label).toBe('Task')
    expect(typeStyle(types, 'libre')).toMatchObject({ label: 'libre', tone: 'slate' })
  })

  it('offers the active types then the free names already used, without duplicates', () => {
    const archived = type('Old', { archivedAt: '2026-01-01T00:00:00Z' })
    expect(typeChoices([...types, archived], ['task', 'bug', 'task', ''])).toEqual([
      'Bug',
      'Idea',
      'task',
    ])
  })

  it('offers the default status of the type only when it exists in the list', () => {
    const statuses = [{ name: 'To do' }, { name: 'In progress' }]
    expect(defaultStatusFor(types, 'Bug', statuses)).toBe('In progress')
    expect(defaultStatusFor(types, 'Bug', [{ name: 'To do' }])).toBe('')
    expect(defaultStatusFor(types, 'Idea', statuses)).toBe('')
  })

  it('attaches a field to the type by its name', () => {
    expect(belongsToType(types[0], 'severity')).toBe(true)
    expect(belongsToType(types[0], 'Budget')).toBe(false)
    expect(belongsToType(undefined, 'Severity')).toBe(false)
  })
})
