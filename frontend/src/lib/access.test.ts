import { describe, expect, it } from 'vitest'
import { canEdit, shareableMembers, shareScopeText, sortGrants } from '@/lib/access'
import type { AccessGrant, HouseholdMember } from '@/types/api'

const member = (patch: Partial<HouseholdMember>): HouseholdMember => ({
  id: 'm',
  email: 'm@girdra.test',
  name: 'M',
  role: 'member',
  status: 'active',
  invitedAt: '2026-12-01T00:00:00Z',
  version: 1,
  ...patch,
})

const grant = (patch: Partial<AccessGrant>): AccessGrant => ({
  id: 'g',
  memberId: 'm',
  level: 'list',
  resourceId: 'l1',
  permission: 'read',
  inherited: false,
  version: 1,
  createdAt: '2026-12-01T00:00:00Z',
  updatedAt: '2026-12-01T00:00:00Z',
  ...patch,
})

describe('access by member and by list', () => {
  it('offers neither the admins nor the removed accesses', () => {
    const values = shareableMembers([
      member({ id: 'z', name: 'Zoé' }),
      member({ id: 'a', name: 'Alex', role: 'reader' }),
      member({ id: 'o', name: 'Alex', role: 'owner' }),
      member({ id: 'b', name: 'Bea', role: 'admin' }),
      member({ id: 'r', name: 'Rémi', archivedAt: '2026-12-01T00:00:00Z' }),
    ])
    expect(values.map((value) => value.id)).toEqual(['a', 'z'])
  })

  it('shows the direct shares before the inherited ones', () => {
    const sorted = sortGrants([
      grant({ id: 'herite', inherited: true, memberId: 'a' }),
      grant({ id: 'direct', memberId: 'b' }),
    ])
    expect(sorted.map((value) => value.id)).toEqual(['direct', 'herite'])
  })

  it('describes what each level opens', () => {
    expect(shareScopeText('space')).toContain('the whole space')
    expect(shareScopeText('item')).toContain('parent rows')
    expect(shareScopeText('view')).toContain('only sees this view')
  })

  it('allows changes without a grant (admin) or with the edit permission', () => {
    expect(canEdit({})).toBe(true)
    expect(canEdit({ access: 'edit' })).toBe(true)
    expect(canEdit({ access: 'read' })).toBe(false)
  })
})
