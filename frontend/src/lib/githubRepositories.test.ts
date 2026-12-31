import { describe, expect, it } from 'vitest'
import type { GitHubListChoice, GitHubListMapping } from '@/types/api'
import { describeAutomations, matchesSearch, repositoryRow, sortRows } from './githubRepositories'

const now = Date.parse('2026-12-31T12:00:00Z')
const list: GitHubListChoice = {
  id: 'dev',
  name: 'Développement',
  statuses: [
    { id: 'todo', name: 'À faire', group: 'active' },
    { id: 'doing', name: 'En cours', group: 'active' },
    { id: 'done', name: 'Terminé', group: 'done' },
  ],
}
const mapping = (extra: Partial<GitHubListMapping> = {}): GitHubListMapping => ({
  repository: 'acme/api',
  listId: 'dev',
  listName: 'Développement',
  openStatusId: 'todo',
  closedStatusId: 'done',
  workflows: [
    { id: 1, name: 'CI', state: 'active' },
    { id: 2, name: 'Production', state: 'active' },
  ],
  workflowRules: [],
  lastEvent: { event: 'push', status: 'processed', receivedAt: '2026-12-30T12:00:00Z' },
  ...extra,
})
/** Les espaces insécables gênent la lecture des attentes. */
const sentences = (value: GitHubListMapping, lists = [list]) =>
  describeAutomations(value, lists).map((entry) => entry.text.replaceAll('\u00a0', ' '))

describe('automatismes d’un dépôt', () => {
  it('décrit chaque automatisme par une phrase', () => {
    expect(sentences(mapping())).toEqual([
      'Quand une issue est ouverte, une carte est créée dans « Développement » au statut « À faire ».',
      'Quand une issue est fermée, sa carte passe à « Terminé » ; si elle est rouverte, la carte revient à « À faire ».',
      'Quand une pull request contenant « Closes » et le numéro d’une carte est fusionnée, la carte passe à « Terminé ».',
    ])
  })

  it('remplace la clôture à la fusion par les règles de workflow', () => {
    const rules = [
      {
        workflowIds: [1, 2],
        branch: 'main',
        sourceStatusIds: ['doing', 'todo'],
        targetStatusId: 'done',
      },
    ]
    const texts = sentences(mapping({ workflowRules: rules }))
    expect(texts).toHaveLength(3)
    expect(texts[2]).toBe(
      'Quand « CI » et « Production » réussissent sur la branche « main », les cartes citées par les pull requests fusionnées passent de « À faire » ou « En cours » à « Terminé ».',
    )
  })

  it('signale une règle en pause sans rétablir la clôture à la fusion', () => {
    const rules = [
      { workflowIds: [1], sourceStatusIds: ['doing'], targetStatusId: 'done', paused: true },
      { workflowIds: [2], sourceStatusIds: ['doing'], targetStatusId: 'done' },
    ]
    const automations = describeAutomations(mapping({ workflowRules: rules }), [list])
    expect(automations.map((entry) => entry.kind)).not.toContain('pull-request')
    expect(automations.slice(2).map((entry) => entry.paused)).toEqual([true, false])
  })

  it('suit le statut de fusion choisi pour la liste', () => {
    const custom = { ...list, pullRequestClosingStatusId: 'doing' }
    expect(sentences(mapping(), [custom])[2]).toContain('la carte passe à « En cours »')
  })

  it('montre un choix supprimé au lieu de le cacher', () => {
    const rules = [{ workflowIds: [9], sourceStatusIds: ['old'], targetStatusId: 'old' }]
    expect(sentences(mapping({ workflowRules: rules }))[2]).toBe(
      'Quand un workflow supprimé réussit, les cartes citées par les pull requests fusionnées passent d’un statut supprimé à un statut supprimé.',
    )
  })

  it('ne promet rien sans liste disponible', () => {
    expect(sentences(mapping({ listId: '' }))).toEqual([])
    expect(sentences(mapping(), [])).toEqual([])
  })
})

describe('état d’un dépôt', () => {
  const health = (
    value: GitHubListMapping,
    errors = [] as { repository?: string; message: string }[],
  ) => repositoryRow(value, [list], errors, now).health

  it('distingue actif, silencieux, sans liste et à corriger', () => {
    expect(health(mapping())).toBe('ok')
    const old = { event: 'push', status: 'processed', receivedAt: '2026-11-01T12:00:00Z' }
    expect(health(mapping({ lastEvent: old }))).toBe('quiet')
    const { lastEvent: _none, ...silent } = mapping()
    expect(health(silent)).toBe('quiet')
    expect(health(mapping({ listId: '' }))).toBe('unlinked')
    expect(health(mapping({ workflowRuleError: 'règle invalide' }))).toBe('error')
    expect(health(mapping({ lastEvent: { ...old, status: 'failed', error: 'refusé' } }))).toBe(
      'error',
    )
    expect(health(mapping(), [{ repository: 'Acme/API', message: 'refusé' }])).toBe('error')
    expect(health(mapping(), [{ repository: 'acme/other', message: 'refusé' }])).toBe('ok')
  })

  it('place les dépôts à corriger en tête et ceux sans liste à la fin', () => {
    const rows = [
      mapping({ repository: 'a', listId: '' }),
      mapping({ repository: 'c' }),
      mapping({ repository: 'b' }),
      mapping({ repository: 'z', statusMappingError: 'liste archivée' }),
    ].map((value) => repositoryRow(value, [list], [], now))
    expect(sortRows(rows).map((row) => row.mapping.repository)).toEqual(['z', 'b', 'c', 'a'])
  })

  it('cherche dans le dépôt et la liste, sans accents ni casse', () => {
    const row = repositoryRow(mapping(), [list], [], now)
    expect(matchesSearch(row, 'API developpement')).toBe(true)
    expect(matchesSearch(row, '')).toBe(true)
    expect(matchesSearch(row, 'web')).toBe(false)
  })
})
