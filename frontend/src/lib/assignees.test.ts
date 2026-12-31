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
  member('old', 'Old', { archivedAt: '2026-12-01T00:00:00Z' }),
]

describe('assignation', () => {
  it('identifies the signed-in person: their record, or the owner', () => {
    expect(assigneeIdOf({ memberId: 'camille' })).toBe('camille')
    expect(assigneeIdOf({})).toBe('owner')
    expect(assigneeIdOf(null)).toBe('')
  })

  it('offers the owner first, without the revoked members', () => {
    expect(assignableMembers(members).map((entry) => entry.id)).toEqual(['owner', 'camille', 'lea'])
  })

  it('shows the assigned members with their photo', () => {
    expect(assigneePeople(['camille', 'inconnu', 'lea'], members)).toEqual([
      { name: 'Camille', src: 'https://example.test/c.png' },
      { name: 'Léa' },
    ])
  })

  it('adds and removes a person', () => {
    expect(toggleAssignee(['lea'], 'camille')).toEqual(['lea', 'camille'])
    expect(toggleAssignee(['lea', 'camille'], 'lea')).toEqual(['camille'])
    expect(toggleAssignee(undefined, 'lea')).toEqual(['lea'])
  })

  it('filters “Assigned to me”, by person or by nobody', () => {
    expect(matchesAssignees(['camille'], 'in', ['me'], 'camille')).toBe(true)
    expect(matchesAssignees(['lea'], 'in', ['me'], 'camille')).toBe(false)
    expect(matchesAssignees(['lea'], 'in', ['me'], '')).toBe(false)
    expect(matchesAssignees(['lea'], 'in', ['camille', 'lea'], 'owner')).toBe(true)
    expect(matchesAssignees([], 'empty', [], 'owner')).toBe(true)
    expect(matchesAssignees(undefined, 'not-empty', [], 'owner')).toBe(false)
    expect(assigneeLabel('me', members)).toBe('me')
    expect(assigneeLabel('lea', members)).toBe('Léa')
  })
})
