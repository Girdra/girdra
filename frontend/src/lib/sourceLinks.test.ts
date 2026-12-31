import { describe, expect, it } from 'vitest'
import type { OrganizationItem } from '@/lib/api'
import {
  emptyListMessage,
  relationPath,
  sourceActionLabel,
  sourcePath,
  sourceUnavailableLabel,
} from './sourceLinks'

const linked = (extra: Partial<OrganizationItem> = {}): OrganizationItem => ({
  id: 'i',
  listId: 'l',
  type: 'task',
  title: 'T',
  description: '',
  status: '',
  order: 1,
  version: 1,
  sourceRef: { domain: 'item', id: 'p1' },
  source: { available: true, listId: 'source-list', itemId: 'p1' },
  ...extra,
})

describe('sourceLinks', () => {
  it('ouvre une relation vers un item dans son adresse sans domaine métier', () => {
    expect(relationPath({ domain: 'item', id: 'equipment-1' })).toEqual({
      path: '/listes',
      query: { item: 'equipment-1' },
    })
  })

  it('mène vers une source générique en scope', () => {
    expect(sourcePath(linked())).toEqual({
      path: '/listes',
      query: { listId: 'source-list', item: 'p1' },
    })
    expect(sourcePath(linked({ sourceRef: { domain: 'follow_up_list', id: 'f1' } }))).toEqual({
      path: '/listes',
      query: { listId: 'f1' },
    })
  })

  it('ne route pas les relations des domaines métier hors scope', () => {
    expect(relationPath({ domain: 'follow_up_list', id: 'l1' })).toEqual({
      path: '/listes',
      query: { listId: 'l1' },
    })
    expect(relationPath({ domain: 'purchases', id: 'p1' })).toBeUndefined()
    expect(relationPath({ domain: 'patrimony', id: 'p1' })).toBeUndefined()
    expect(relationPath({ domain: 'unknown', id: 'x' })).toBeUndefined()
  })

  it('n’offre aucun lien pour une source absente, archivée ou inconnue', () => {
    expect(sourcePath(linked({ source: { available: false } }))).toBeUndefined()
    expect(sourcePath(linked({ source: { available: true, archived: true } }))).toBeUndefined()
    expect(sourcePath(linked({ sourceRef: { domain: 'inconnu', id: 'x' } }))).toBeUndefined()
    expect(sourcePath({ ...linked(), sourceRef: undefined as never })).toBeUndefined()
  })

  it('explique pourquoi la source est indisponible', () => {
    expect(sourceUnavailableLabel(linked({ source: { available: true, archived: true } }))).toBe(
      'Source archivée',
    )
    expect(sourceUnavailableLabel(linked({ source: { available: false } }))).toBe(
      'Source indisponible',
    )
    expect(sourceUnavailableLabel(linked())).toBe('Source liée disponible en lecture seule.')
  })

  it('utilise des libellés génériques pour une source en scope', () => {
    expect(sourceActionLabel(linked())).toBe('Ouvrir l’élément lié')
    expect(sourceActionLabel(linked({ sourceRef: { domain: 'x', id: 'y' } }))).toBe(
      'Ouvrir l’élément lié',
    )
    expect(emptyListMessage()).toBe('Aucun élément.')
  })
})
