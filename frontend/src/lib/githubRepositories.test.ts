import { describe, expect, it } from 'vitest'
import type { GitHubListChoice, GitHubListMapping } from '@/types/api'
import { describeAutomations, matchesSearch, repositoryRow, sortRows } from './githubRepositories'

const now = Date.parse('2026-12-31T12:00:00Z')
const list: GitHubListChoice = {
  id: 'dev',
  name: 'Development',
  statuses: [
    { id: 'todo', name: 'To do', group: 'active' },
    { id: 'doing', name: 'In progress', group: 'active' },
    { id: 'done', name: 'Done', group: 'done' },
  ],
}
const mapping = (extra: Partial<GitHubListMapping> = {}): GitHubListMapping => ({
  repository: 'acme/api',
  listId: 'dev',
  listName: 'Development',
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
/** Non-breaking spaces make the expectations hard to read. */
const sentences = (value: GitHubListMapping, lists = [list]) =>
  describeAutomations(value, lists).map((entry) => entry.text.replaceAll('\u00a0', ' '))

describe('automations of a repository', () => {
  it('describes each automation with a sentence', () => {
    expect(sentences(mapping())).toEqual([
      'When an issue is opened, an item is created in “Development” with the status “To do”.',
      'When an issue is closed, its item moves to “Done”; if the issue is reopened, the item returns to “To do”.',
      'When a pull request that contains “Closes” and the number of an item is merged, the item moves to “Done”.',
    ])
  })

  it('replaces the closing on merge by the workflow rules', () => {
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
      'When “CI” and “Production” succeed on the branch “main”, the items mentioned by the merged pull requests move from “To do” or “In progress” to “Done”.',
    )
  })

  it('describes a rule triggered by the merge, with the branch that the pull request targets', () => {
    const rules = [
      {
        workflowIds: [],
        onMerge: true,
        branch: 'main',
        sourceStatusIds: ['doing'],
        targetStatusId: 'done',
      },
      { workflowIds: [], onMerge: true, sourceStatusIds: ['todo'], targetStatusId: 'done' },
    ]
    const texts = sentences(mapping({ workflowRules: rules }))
    expect(texts).toHaveLength(4)
    expect(texts[2]).toBe(
      'When a pull request is merged into the branch “main”, the items it mentions move from “In progress” to “Done”.',
    )
    expect(texts[3]).toBe(
      'When a pull request is merged, the items it mentions move from “To do” to “Done”.',
    )
  })

  it('reports a paused rule without restoring the closing on merge', () => {
    const rules = [
      { workflowIds: [1], sourceStatusIds: ['doing'], targetStatusId: 'done', paused: true },
      { workflowIds: [2], sourceStatusIds: ['doing'], targetStatusId: 'done' },
    ]
    const automations = describeAutomations(mapping({ workflowRules: rules }), [list])
    expect(automations.map((entry) => entry.kind)).not.toContain('pull-request')
    expect(automations.slice(2).map((entry) => entry.paused)).toEqual([true, false])
  })

  it('follows the merge status chosen for the list', () => {
    const custom = { ...list, pullRequestClosingStatusId: 'doing' }
    expect(sentences(mapping(), [custom])[2]).toContain('the item moves to “In progress”')
  })

  it('shows a deleted choice instead of hiding it', () => {
    const rules = [{ workflowIds: [9], sourceStatusIds: ['old'], targetStatusId: 'old' }]
    expect(sentences(mapping({ workflowRules: rules }))[2]).toBe(
      'When a deleted workflow succeeds, the items mentioned by the merged pull requests move from a deleted status to a deleted status.',
    )
  })

  it('promises nothing without an available list', () => {
    expect(sentences(mapping({ listId: '' }))).toEqual([])
    expect(sentences(mapping(), [])).toEqual([])
  })
})

describe('state of a repository', () => {
  const health = (
    value: GitHubListMapping,
    errors = [] as { repository?: string; message: string }[],
  ) => repositoryRow(value, [list], errors, now).health

  it('tells active, silent, without a list and to fix apart', () => {
    expect(health(mapping())).toBe('ok')
    const old = { event: 'push', status: 'processed', receivedAt: '2026-11-01T12:00:00Z' }
    expect(health(mapping({ lastEvent: old }))).toBe('quiet')
    const { lastEvent: _none, ...silent } = mapping()
    expect(health(silent)).toBe('quiet')
    expect(health(mapping({ listId: '' }))).toBe('unlinked')
    expect(health(mapping({ workflowRuleError: 'invalid rule' }))).toBe('error')
    expect(health(mapping({ lastEvent: { ...old, status: 'failed', error: 'refused' } }))).toBe(
      'error',
    )
    expect(health(mapping(), [{ repository: 'Acme/API', message: 'refused' }])).toBe('error')
    expect(health(mapping(), [{ repository: 'acme/other', message: 'refused' }])).toBe('ok')
    const coded = repositoryRow(
      mapping(),
      [list],
      [
        {
          repository: 'acme/api',
          code: 'github_issue_not_synced',
          message: 'legacy fallback',
          params: { number: '771', reason: 'link unavailable' },
        },
      ],
      now,
    )
    expect(coded.problems).toContain(
      'The last synchronization failed: Issue #771 was not synchronized: link unavailable',
    )
  })

  it('puts the repositories to fix first and the ones without a list last', () => {
    const rows = [
      mapping({ repository: 'a', listId: '' }),
      mapping({ repository: 'c' }),
      mapping({ repository: 'b' }),
      mapping({ repository: 'z', statusMappingError: 'archived list' }),
    ].map((value) => repositoryRow(value, [list], [], now))
    expect(sortRows(rows).map((row) => row.mapping.repository)).toEqual(['z', 'b', 'c', 'a'])
  })

  it('searches in the repository and the list, whatever the accents and the case', () => {
    const row = repositoryRow(mapping(), [list], [], now)
    expect(matchesSearch(row, 'API development')).toBe(true)
    expect(matchesSearch(row, '')).toBe(true)
    expect(matchesSearch(row, 'web')).toBe(false)
  })
})
