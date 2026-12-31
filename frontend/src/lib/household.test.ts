import { describe, expect, it } from 'vitest'
import { memberState, roleLabel, sortMembers } from './household'
import { isAdminRole } from '@/composables/useAuth'
import type { HouseholdMember } from '@/types/api'

const member = (overrides: Partial<HouseholdMember>): HouseholdMember => ({
  id: overrides.email ?? 'id',
  email: 'a@example.com',
  name: 'A',
  role: 'member',
  status: 'active',
  invitedAt: '2026-11-30T10:00:00Z',
  version: 1,
  ...overrides,
})

describe('household', () => {
  it('orders the owner, active members, invitations then revoked members', () => {
    const sorted = sortMembers([
      member({ email: 'revoked@x.fr', name: 'Zoé', archivedAt: '2026-11-30T11:00:00Z' }),
      member({ email: 'invited@x.fr', name: 'Bob', status: 'invited' }),
      member({ email: 'active@x.fr', name: 'Camille' }),
      member({ email: 'owner@x.fr', name: 'Alex', role: 'owner' }),
    ])
    expect(sorted.map((value) => value.email)).toEqual([
      'owner@x.fr',
      'active@x.fr',
      'invited@x.fr',
      'revoked@x.fr',
    ])
  })

  it('names states and roles in French', () => {
    expect(memberState(member({ status: 'invited' }))).toBe('Invited')
    expect(memberState(member({ archivedAt: '2026-11-30T11:00:00Z' }))).toBe('Access removed')
    expect(memberState(member({}))).toBe('Active')
    expect(roleLabel('reader')).toBe('Read only')
  })

  it('treats a session without role as the owner', () => {
    expect(isAdminRole(undefined)).toBe(true)
    expect(isAdminRole('admin')).toBe(true)
    expect(isAdminRole('member')).toBe(false)
    expect(isAdminRole('reader')).toBe(false)
  })
})
