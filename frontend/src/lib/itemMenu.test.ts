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
  title: 'Isoler les combles',
  description: '',
  status: 'En cours',
  order: 1024,
  version: 3,
  ...extra,
})

const input = (extra: Partial<ItemMenuInput> = {}): ItemMenuInput => ({
  item: item(),
  readonlyList: false,
  statuses: [
    { id: 's1', name: 'À faire', group: 'active' },
    { id: 's2', name: 'En cours', group: 'active' },
  ],
  lists: [
    { id: 'l1', name: 'Maison' },
    { id: 'l2', name: 'Jardin' },
  ],
  openMode: 'panel',
  types: [
    { id: 'task', name: 'Tâche' },
    { id: 'bug', name: 'Bug' },
  ],
  favorite: false,
  ...extra,
})

const find = (entries: MenuEntry[], id: string) => entries.find((entry) => entry.id === id)
const ids = (entries: MenuEntry[]) =>
  entries.filter((entry) => entry.kind !== 'separator').map((entry) => entry.id)

describe('menu d’un item', () => {
  it('propose toutes les actions prévues, « Déplacer vers… » restant une option parmi d’autres', () => {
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

  it('désactive « Aller au parent », « Monter » et « Descendre » quand ils n’ont pas de sens', () => {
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

  it('coche la valeur courante des sous-menus', () => {
    const entries = itemMenu(input({ openMode: 'modal' }))
    const checked = (id: string) => {
      const entry = find(entries, id)
      return entry?.kind === 'sub' ? entry.options.filter((o) => o.checked).map((o) => o.id) : []
    }
    expect(checked('open-in')).toEqual(['open-in:modal'])
    expect(checked('move-list')).toEqual(['move-list:l1'])
    expect(checked('move-column')).toEqual(['move-column:En cours'])
    expect(checked('type')).toEqual(['type:task'])
  })

  it('désactive avec sa raison une action indisponible', () => {
    const entries = itemMenu(input())
    expect(find(entries, 'assign')).not.toHaveProperty('disabled')
    expect(find(itemMenu(input({ readonlyList: true })), 'assign')).toMatchObject({
      disabled: true,
      reason: expect.stringContaining('lecture seule'),
    })
    expect(find(entries, 'priority')).toMatchObject({
      disabled: true,
      reason: expect.stringContaining('Priorité'),
    })
    expect(find(entries, 'parent-detach')).toMatchObject({
      disabled: true,
      reason: 'Cet élément n’a pas de parent.',
    })
  })

  it('active la priorité quand la liste a un champ dédié', () => {
    const entries = itemMenu(
      input({ priority: { fieldId: 'f1', options: ['Haute', 'Basse'], current: 'Basse' } }),
    )
    const priority = find(entries, 'priority')
    expect(priority).not.toHaveProperty('disabled')
    expect(priority).toMatchObject({
      options: [
        { id: 'priority:Haute', checked: false },
        { id: 'priority:Basse', checked: true },
      ],
    })
  })

  it('permet de détacher un item qui a un parent et de changer son parent', () => {
    const entries = itemMenu(input({ item: item({ parentId: 'p1' }) }))
    expect(find(entries, 'parent-detach')).not.toHaveProperty('disabled')
    expect(find(entries, 'parent-set')).toMatchObject({ label: 'Changer le parent…' })
  })

  it('n’autorise pas à changer de liste un item qui a un parent ou des enfants', () => {
    for (const extra of [{ parentId: 'p1' }, { isParent: true }]) {
      const entry = find(itemMenu(input({ item: item(extra) })), 'move-list')
      expect(entry).toMatchObject({ disabled: true, reason: expect.stringContaining('Détachez') })
    }
  })

  it('verrouille les modifications d’un item lié à une source ou d’une liste en lecture seule', () => {
    const linked = itemMenu(input({ item: item({ sourceRef: { domain: 'purchases', id: 'a' } }) }))
    for (const id of ['rename', 'duplicate', 'archive', 'due', 'type'])
      expect(find(linked, id), id).toMatchObject({ disabled: true })
    expect(find(linked, 'open')).not.toHaveProperty('disabled')
    expect(find(linked, 'copy-link')).not.toHaveProperty('disabled')
    expect(lockReason(item(), true)).toBe('Cette liste est en lecture seule.')
    expect(lockReason(item(), false)).toBeUndefined()
  })

  it('propose de retirer une échéance seulement quand il y en a une', () => {
    const options = (entries: MenuEntry[]) => {
      const due = find(entries, 'due')
      return due?.kind === 'sub' ? due.options.map((o) => o.id) : []
    }
    expect(options(itemMenu(input()))).not.toContain('due:none')
    expect(options(itemMenu(input({ item: item({ dueAt: '2026-11-01T00:00:00Z' }) })))).toContain(
      'due:none',
    )
  })

  it('alterne favoris', () => {
    expect(find(itemMenu(input({ favorite: true })), 'favorite')).toMatchObject({
      label: 'Retirer des favoris',
    })
  })

  it('ne propose aucune suppression physique, seulement l’archivage logique', () => {
    const labels = itemMenu(input())
      .filter((entry) => entry.kind !== 'separator')
      .map((entry) => entry.label.toLowerCase())
    expect(labels.some((label) => label.includes('supprim'))).toBe(false)
    expect(find(itemMenu(input()), 'archive')).toMatchObject({ label: 'Archiver', danger: true })
  })
})

describe('raccourcis dans les menus', () => {
  it('affiche le raccourci du registre à côté des actions qui en ont un', () => {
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

describe('menu d’un item archivé', () => {
  it('restaure et consulte sans rien modifier', () => {
    const entries = archivedItemMenu()
    expect(ids(entries)).toEqual(['restore', 'open-readonly', 'copy-link'])
  })
})

describe('menu d’un conteneur', () => {
  it('adapte les actions à la liste, au dossier et à l’espace', () => {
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

  it('propose « Partager… » aux administrateurs seulement', () => {
    const base = { canMoveUp: true, canMoveDown: true }
    expect(ids(containerMenu({ kind: 'space', ...base, canShare: true }))).toContain('share')
    expect(ids(containerMenu({ kind: 'space', ...base }))).not.toContain('share')
    expect(ids(itemMenu({ ...input(), canShare: true }))).toContain('share')
    expect(ids(itemMenu(input()))).not.toContain('share')
  })

  it('réduit le menu d’un membre à ses favoris et, s’il modifie, à l’ajout', () => {
    expect(ids(memberContainerMenu({ kind: 'list', canAdd: true }))).toEqual([
      'new-item',
      'favorite',
    ])
    expect(ids(memberContainerMenu({ kind: 'list', canAdd: false }))).toEqual(['favorite'])
    expect(memberContainerMenu({ kind: 'space', canAdd: true })).toEqual([])
  })

  it('verrouille un élément partagé en lecture et une ligne parente', () => {
    expect(lockReason({ ...input().item, access: 'read' }, false)).toContain('lecture seule')
    expect(lockReason({ ...input().item, accessPath: true }, false)).toContain('Ligne parente')
    expect(lockReason({ ...input().item, access: 'edit' }, false)).toBeUndefined()
  })

  it('désactive Monter et Descendre aux extrémités, avec leur raison', () => {
    const entries = containerMenu({ kind: 'list', canMoveUp: false, canMoveDown: true })
    expect(find(entries, 'up')).toMatchObject({ disabled: true, reason: expect.any(String) })
    expect(find(entries, 'down')).not.toHaveProperty('disabled')
  })

  it('propose de configurer statuts, champs, vues et modèles', () => {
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
