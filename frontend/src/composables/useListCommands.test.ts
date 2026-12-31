import { describe, expect, it, vi } from 'vitest'
import { useListCommands } from '@/composables/useListCommands'

const command = (kind: 'create-item' | 'apply-view', extra = {}) => ({
  id: 'command',
  label: 'Commande',
  kind,
  ...extra,
})

describe('useListCommands', () => {
  it('creates the configured type and opens the created item', async () => {
    const item = { id: 'new' } as never
    const createItem = vi.fn().mockResolvedValue(item)
    const openItem = vi.fn()
    const runner = useListCommands({
      list: () => ({ id: 'list' }) as never,
      views: { tabs: { value: [] }, open: vi.fn() } as never,
      createItem,
      openItem,
    })

    await runner.run(command('create-item', { itemType: 'note' }))

    expect(createItem).toHaveBeenCalledWith('note')
    expect(openItem).toHaveBeenCalledWith(item)
  })

  it('uses the configured default for an empty or legacy task command type', async () => {
    const createItem = vi.fn().mockResolvedValue(undefined)
    const runner = useListCommands({
      list: () => ({ id: 'list' }) as never,
      views: { tabs: { value: [] }, open: vi.fn() } as never,
      createItem,
      openItem: vi.fn(),
      defaultItemType: async () => 'Bug',
    })

    await runner.run(command('create-item', { itemType: 'task' }))
    await runner.run(command('create-item', { itemType: '' }))

    expect(createItem).toHaveBeenNthCalledWith(1, 'Bug')
    expect(createItem).toHaveBeenNthCalledWith(2, 'Bug')
  })

  it('applies only an existing view and ignores an unavailable target', async () => {
    const open = vi.fn()
    const runner = useListCommands({
      list: () => ({ id: 'list' }) as never,
      views: { tabs: { value: [{ id: 'view-1' }] }, open } as never,
      createItem: vi.fn(),
      openItem: vi.fn(),
    })

    await runner.run(command('apply-view', { targetId: 'view-1' }))
    await runner.run(command('apply-view', { targetId: 'missing' }))

    expect(open).toHaveBeenCalledTimes(1)
    expect(open).toHaveBeenCalledWith('view-1')
  })

  it('does not execute archived commands', async () => {
    const createItem = vi.fn()
    const runner = useListCommands({
      list: () => ({ id: 'list' }) as never,
      views: { tabs: { value: [] }, open: vi.fn() } as never,
      createItem,
      openItem: vi.fn(),
    })

    await runner.run(command('create-item', { archived: true }))

    expect(createItem).not.toHaveBeenCalled()
  })
})
