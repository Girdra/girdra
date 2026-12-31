import { describe, expect, it } from 'vitest'
import type { ListStatus, OrganizationItem } from '@/lib/api'
import { boardColumns, completionFor, statusColor, statusRank } from './board'

const statuses: ListStatus[] = [
  { id: '1', name: 'À faire', color: 'gray', group: 'active' },
  { id: '2', name: 'En cours', color: 'blue', group: 'active' },
  { id: '3', name: 'Terminé', color: 'green', group: 'done' },
]
const item = (
  id: string,
  status = '',
  extra: Partial<OrganizationItem> = {},
): OrganizationItem => ({
  id,
  listId: 'l',
  type: 'task',
  title: id,
  description: '',
  status,
  order: 1,
  version: 1,
  ...extra,
})

describe('boardColumns', () => {
  it('crée une colonne par statut dans l’ordre du workflow, même vide', () => {
    const columns = boardColumns(statuses, [item('a', 'En cours')])
    expect(columns.map((column) => [column.label, column.items.length])).toEqual([
      ['À faire', 0],
      ['En cours', 1],
      ['Terminé', 0],
    ])
    expect(columns[1]).toMatchObject({
      color: 'blue',
      group: 'active',
      defined: true,
      key: 'En cours',
    })
  })

  it('ajoute les statuts que seuls les éléments portent, triés, puis « Sans statut »', () => {
    const columns = boardColumns(statuses, [
      item('a', 'Zèbre'),
      item('b', 'Abeille'),
      item('c'),
      item('d', 'À faire'),
    ])
    expect(columns.map((column) => column.label)).toEqual([
      'À faire',
      'En cours',
      'Terminé',
      'Abeille',
      'Zèbre',
      'Sans statut',
    ])
    expect(columns.at(-1)).toMatchObject({ key: '', defined: false, group: 'unknown' })
    expect(columns[3]).toMatchObject({ defined: false, group: 'unknown' })
  })

  it('n’affiche « Sans statut » que s’il y a des éléments concernés', () => {
    expect(boardColumns(statuses, []).map((column) => column.label)).not.toContain('Sans statut')
  })

  it('une liste de projection sans statut propre tire ses colonnes de ses éléments', () => {
    const columns = boardColumns(
      [],
      [item('a', 'confirmé'), item('b', 'brouillon'), item('c', 'confirmé')],
    )
    expect(columns.map((column) => [column.label, column.items.length])).toEqual([
      ['brouillon', 1],
      ['confirmé', 2],
    ])
  })

  it('utilise le statut de la source métier quand il existe', () => {
    const linked = item('a', 'brut', { source: { available: true, status: 'commandé' } })
    expect(boardColumns([], [linked]).map((column) => column.label)).toEqual(['commandé'])
  })

  it('garde l’ordre d’arrivée des éléments dans une colonne', () => {
    const columns = boardColumns(statuses, [item('b', 'À faire'), item('a', 'À faire')])
    expect(columns[0]!.items.map((entry) => entry.id)).toEqual(['b', 'a'])
  })
})

describe('statusRank', () => {
  it('range connus, inconnus puis sans statut', () => {
    expect(statusRank(statuses, 'En cours')).toBe(1)
    expect(statusRank(statuses, 'Autre')).toBe(3)
    expect(statusRank(statuses, '')).toBeGreaterThan(statusRank(statuses, 'Autre'))
  })
})

describe('completionFor', () => {
  const now = () => new Date('2026-10-25T10:00:00Z')

  it('date l’achèvement dans un statut terminé ou fermé, sinon réouvre', () => {
    expect(completionFor(statuses, 'Terminé', now)).toBe('2026-10-25T10:00:00.000Z')
    expect(completionFor([{ id: '9', name: 'Clos', group: 'closed' }], 'Clos', now)).toBe(
      '2026-10-25T10:00:00.000Z',
    )
    expect(completionFor(statuses, 'En cours', now)).toBeNull()
    expect(completionFor(statuses, 'Inconnu', now)).toBeNull()
  })
})

describe('statusColor', () => {
  it('résout les noms de la palette et laisse passer les couleurs hexadécimales', () => {
    expect(statusColor('blue')).toBe('#3b82f6')
    expect(statusColor('#112233')).toBe('#112233')
    expect(statusColor('inconnue')).toBe('')
    expect(statusColor()).toBe('')
  })
})
