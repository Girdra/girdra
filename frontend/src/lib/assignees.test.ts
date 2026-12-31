import { describe, expect, it } from 'vitest'
import {
  assignableMembers,
  assigneeIdOf,
  assigneeLabel,
  assigneePeople,
  matchesAssignees,
  toggleAssignee,
} from '@/lib/assignees'
import type { HouseholdMember } from '@/types/api'

const member = (
  id: string,
  name: string,
  extra: Partial<HouseholdMember> = {},
): HouseholdMember => ({
  id,
  email: `${id}@girdra.test`,
  name,
  role: 'member',
  status: 'active',
  invitedAt: '2026-12-01T00:00:00Z',
  version: 1,
  ...extra,
})

const members = [
  member('lea', 'Léa'),
  member('owner', 'Alex', { role: 'owner' }),
  member('camille', 'Camille', { picture: 'https://example.test/c.png' }),
  member('old', 'Ancien', { archivedAt: '2026-12-01T00:00:00Z' }),
]

describe('assignation', () => {
  it('identifie la personne connectée : sa fiche, ou le propriétaire', () => {
    expect(assigneeIdOf({ memberId: 'camille' })).toBe('camille')
    expect(assigneeIdOf({})).toBe('owner')
    expect(assigneeIdOf(null)).toBe('')
  })

  it('propose le propriétaire en tête, sans les membres révoqués', () => {
    expect(assignableMembers(members).map((entry) => entry.id)).toEqual(['owner', 'camille', 'lea'])
  })

  it('montre les personnes assignées avec leur photo', () => {
    expect(assigneePeople(['camille', 'inconnu', 'lea'], members)).toEqual([
      { name: 'Camille', src: 'https://example.test/c.png' },
      { name: 'Léa' },
    ])
  })

  it('ajoute et retire une personne', () => {
    expect(toggleAssignee(['lea'], 'camille')).toEqual(['lea', 'camille'])
    expect(toggleAssignee(['lea', 'camille'], 'lea')).toEqual(['camille'])
    expect(toggleAssignee(undefined, 'lea')).toEqual(['lea'])
  })

  it('filtre « Assigné à moi », à quelqu’un ou à personne', () => {
    expect(matchesAssignees(['camille'], 'in', ['me'], 'camille')).toBe(true)
    expect(matchesAssignees(['lea'], 'in', ['me'], 'camille')).toBe(false)
    expect(matchesAssignees(['lea'], 'in', ['me'], '')).toBe(false)
    expect(matchesAssignees(['lea'], 'in', ['camille', 'lea'], 'owner')).toBe(true)
    expect(matchesAssignees([], 'empty', [], 'owner')).toBe(true)
    expect(matchesAssignees(undefined, 'not-empty', [], 'owner')).toBe(false)
    expect(assigneeLabel('me', members)).toBe('moi')
    expect(assigneeLabel('lea', members)).toBe('Léa')
  })
})
