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

describe('accès par utilisateur et par liste', () => {
  it('ne propose ni les administrateurs ni les accès retirés', () => {
    const values = shareableMembers([
      member({ id: 'z', name: 'Zoé' }),
      member({ id: 'a', name: 'Alex', role: 'reader' }),
      member({ id: 'o', name: 'Alex', role: 'owner' }),
      member({ id: 'b', name: 'Bea', role: 'admin' }),
      member({ id: 'r', name: 'Rémi', archivedAt: '2026-12-01T00:00:00Z' }),
    ])
    expect(values.map((value) => value.id)).toEqual(['a', 'z'])
  })

  it('montre les partages directs avant les partages hérités', () => {
    const sorted = sortGrants([
      grant({ id: 'herite', inherited: true, memberId: 'a' }),
      grant({ id: 'direct', memberId: 'b' }),
    ])
    expect(sorted.map((value) => value.id)).toEqual(['direct', 'herite'])
  })

  it('décrit ce qu’ouvre chaque niveau', () => {
    expect(shareScopeText('space')).toContain('tout l’espace')
    expect(shareScopeText('item')).toContain('lignes parentes')
    expect(shareScopeText('view')).toContain('cette vue seule')
  })

  it('laisse modifier sans droit (administrateur) ou avec le droit de modification', () => {
    expect(canEdit({})).toBe(true)
    expect(canEdit({ access: 'edit' })).toBe(true)
    expect(canEdit({ access: 'read' })).toBe(false)
  })
})
