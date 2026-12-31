import { describe, expect, it } from 'vitest'
import type { OrganizationItem } from '@/lib/api'
import {
  archivedItemMenu,
  containerMenu,
  itemMenu,
  lockReason,
  memberContainerMenu,
  type ItemMenuInput,
  type MenuEntry,
} from './itemMenu'

const item = (extra: Partial<OrganizationItem> = {}): OrganizationItem => ({
  id: 'i1',
  listId: 'l1',
  type: 'task',
  title: 'Insulate the attic',
  description: '',
  status: 'In progress',
  order: 1024,
  version: 3,
  ...extra,
})

const input = (extra: Partial<ItemMenuInput> = {}): ItemMenuInput => ({
  item: item(),
  readonlyList: false,
  statuses: [
    { id: 's1', name: 'To do', group: 'active' },
    { id: 's2', name: 'In progress', group: 'active' },
  ],
  lists: [
    { id: 'l1', name: 'Home' },
    { id: 'l2', name: 'Garden' },
  ],
  openMode: 'panel',
  types: [
    { id: 'task', name: 'Task' },
    { id: 'bug', name: 'Bug' },
  ],
  favorite: false,
  ...extra,
})

const find = (entries: MenuEntry[], id: string) => entries.find((entry) => entry.id === id)
const ids = (entries: MenuEntry[]) =>
  entries.filter((entry) => entry.kind !== 'separator').map((entry) => entry.id)

describe('menu of an item', () => {
  it('offers all the planned actions, with “Move to…” as one option among others', () => {
    expect(ids(itemMenu(input()))).toEqual([
      'open',
      'open-in',
      'rename',
      'duplicate',
      'copy-link',
      'copy-public-id',
      'type',
      'assign',
      'due',
      'priority',
      'subitem',
      'parent-set',
      'parent-detach',
      'parent-open',
      'sibling-up',
      'sibling-down',
      'move-list',
      'move-column',
      'favorite',
      'save-template',
      'archive',
    ])
  })

  it('disables “Go to parent”, “Move up” and “Move down” when they make no sense', () => {
    const entries = itemMenu(input())
    expect(find(entries, 'parent-open')).toMatchObject({ disabled: true })
    expect(find(entries, 'sibling-up')).toMatchObject({ disabled: true })
    const placed = itemMenu(
      input({
        item: { ...input().item, parentId: 'p1' },
        position: { canUp: true, canDown: false },
      }),
    )
    expect(find(placed, 'parent-open')).not.toMatchObject({ disabled: true })
    expect(find(placed, 'sibling-up')).not.toMatchObject({ disabled: true })
    expect(find(placed, 'sibling-down')).toMatchObject({ disabled: true })
  })

  it('checks the current value of the submenus', () => {
    const entries = itemMenu(input({ openMode: 'modal' }))
    const checked = (id: string) => {
      const entry = find(entries, id)
      return entry?.kind === 'sub' ? entry.options.filter((o) => o.checked).map((o) => o.id) : []
    }
    expect(checked('open-in')).toEqual(['open-in:modal'])
    expect(checked('move-list')).toEqual(['move-list:l1'])
    expect(checked('move-column')).toEqual(['move-column:In progress'])
    expect(checked('type')).toEqual(['type:task'])
  })

  it('disables an unavailable action with its reason', () => {
    const entries = itemMenu(input())
    expect(find(entries, 'assign')).not.toHaveProperty('disabled')
    expect(find(itemMenu(input({ readonlyList: true })), 'assign')).toMatchObject({
      disabled: true,
      reason: expect.stringContaining('read only'),
    })
    expect(find(entries, 'priority')).toMatchObject({
      disabled: true,
      reason: expect.stringContaining('Priority'),
    })
    expect(find(entries, 'parent-detach')).toMatchObject({
      disabled: true,
      reason: 'This item has no parent.',
    })
  })

  it('enables the priority when the list has a dedicated field', () => {
    const entries = itemMenu(
      input({ priority: { fieldId: 'f1', options: ['High', 'Low'], current: 'Low' } }),
    )
    const priority = find(entries, 'priority')
    expect(priority).not.toHaveProperty('disabled')
    expect(priority).toMatchObject({
      options: [
        { id: 'priority:High', checked: false },
        { id: 'priority:Low', checked: true },
      ],
    })
  })

  it('lets an item with a parent be detached or get another parent', () => {
    const entries = itemMenu(input({ item: item({ parentId: 'p1' }) }))
    expect(find(entries, 'parent-detach')).not.toHaveProperty('disabled')
    expect(find(entries, 'parent-set')).toMatchObject({ label: 'Change the parent…' })
  })

  it('does not let an item with a parent or children change list', () => {
    for (const extra of [{ parentId: 'p1' }, { isParent: true }]) {
      const entry = find(itemMenu(input({ item: item(extra) })), 'move-list')
      expect(entry).toMatchObject({ disabled: true, reason: expect.stringContaining('Detach') })
    }
  })

  it('locks the changes of an item linked to a source or of a read-only list', () => {
    const linked = itemMenu(input({ item: item({ sourceRef: { domain: 'purchases', id: 'a' } }) }))
    for (const id of ['rename', 'duplicate', 'archive', 'due', 'type'])
      expect(find(linked, id), id).toMatchObject({ disabled: true })
    expect(find(linked, 'open')).not.toHaveProperty('disabled')
    expect(find(linked, 'copy-link')).not.toHaveProperty('disabled')
    expect(lockReason(item(), true)).toBe('This list is read only.')
    expect(lockReason(item(), false)).toBeUndefined()
  })

  it('offers to remove a due date only when there is one', () => {
    const options = (entries: MenuEntry[]) => {
      const due = find(entries, 'due')
      return due?.kind === 'sub' ? due.options.map((o) => o.id) : []
    }
    expect(options(itemMenu(input()))).not.toContain('due:none')
    expect(options(itemMenu(input({ item: item({ dueAt: '2026-11-01T00:00:00Z' }) })))).toContain(
      'due:none',
    )
  })

  it('toggles the favorites', () => {
    expect(find(itemMenu(input({ favorite: true })), 'favorite')).toMatchObject({
      label: 'Remove from favorites',
    })
  })

  it('offers no physical deletion, only the logical archiving', () => {
    const labels = itemMenu(input())
      .filter((entry) => entry.kind !== 'separator')
      .map((entry) => entry.label.toLowerCase())
    expect(labels.some((label) => label.includes('supprim'))).toBe(false)
    expect(find(itemMenu(input()), 'archive')).toMatchObject({ label: 'Archive', danger: true })
  })
})

describe('shortcuts in the menus', () => {
  it('shows the shortcut of the registry next to the actions that have one', () => {
    const entries = itemMenu(input())
    const hint = (id: string) => {
      const entry = find(entries, id)
      return entry?.kind === 'action' ? entry.shortcut : undefined
    }
    expect(hint('rename')).toBe('F2')
    expect(hint('archive')).toBe('⌫')
    expect(hint('open')).toBe('↵')
    expect(hint('duplicate')).toMatch(/D$/)
    expect(hint('copy-link')).toMatch(/L$/)
    expect(hint('subitem')).toBeUndefined()
  })
})

describe('menu of an archived item', () => {
  it('restores and opens without changing anything', () => {
    const entries = archivedItemMenu()
    expect(ids(entries)).toEqual(['restore', 'open-readonly', 'copy-link'])
  })
})

describe('menu of a container', () => {
  it('adapts the actions to the list, the folder and the space', () => {
    const base = { canMoveUp: true, canMoveDown: true }
    expect(ids(containerMenu({ kind: 'list', ...base }))).toEqual([
      'new-item',
      'rename',
      'configure',
      'duplicate',
      'move',
      'up',
      'down',
      'favorite',
      'archive',
    ])
    expect(ids(containerMenu({ kind: 'folder', ...base }))).toEqual([
      'new-item',
      'rename',
      'duplicate',
      'up',
      'down',
      'archive',
    ])
    expect(ids(containerMenu({ kind: 'space', ...base }))).toContain('new-folder')
  })

  it('offers “Share…” to the admins only', () => {
    const base = { canMoveUp: true, canMoveDown: true }
    expect(ids(containerMenu({ kind: 'space', ...base, canShare: true }))).toContain('share')
    expect(ids(containerMenu({ kind: 'space', ...base }))).not.toContain('share')
    expect(ids(itemMenu({ ...input(), canShare: true }))).toContain('share')
    expect(ids(itemMenu(input()))).not.toContain('share')
  })

  it('reduces the menu of a member to their favorites and, with edit access, to the creation', () => {
    expect(ids(memberContainerMenu({ kind: 'list', canAdd: true }))).toEqual([
      'new-item',
      'favorite',
    ])
    expect(ids(memberContainerMenu({ kind: 'list', canAdd: false }))).toEqual(['favorite'])
    expect(memberContainerMenu({ kind: 'space', canAdd: true })).toEqual([])
  })

  it('locks an item shared as read-only and a parent row', () => {
    expect(lockReason({ ...input().item, access: 'read' }, false)).toContain('read only')
    expect(lockReason({ ...input().item, accessPath: true }, false)).toContain('Parent row')
    expect(lockReason({ ...input().item, access: 'edit' }, false)).toBeUndefined()
  })

  it('disables Move up and Move down at both ends, with their reason', () => {
    const entries = containerMenu({ kind: 'list', canMoveUp: false, canMoveDown: true })
    expect(find(entries, 'up')).toMatchObject({ disabled: true, reason: expect.any(String) })
    expect(find(entries, 'down')).not.toHaveProperty('disabled')
  })

  it('offers to configure statuses, fields, views and templates', () => {
    const configure = find(
      containerMenu({ kind: 'list', canMoveUp: true, canMoveDown: true }),
      'configure',
    )
    expect(configure?.kind === 'sub' && configure.options.map((o) => o.id)).toEqual([
      'configure:statuses',
      'configure:fields',
      'configure:views',
      'configure:templates',
    ])
  })
})
