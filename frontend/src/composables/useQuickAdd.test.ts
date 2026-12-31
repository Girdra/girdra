import { ref } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { api, type OrganizationItem, type OrganizationList } from '@/lib/api'
import { useQuickAdd } from './useQuickAdd'
import type { useItemActions } from './useItemActions'

const item = (id: string, status: string): OrganizationItem =>
  ({
    id,
    listId: 'list-1',
    type: 'task',
    title: id,
    description: '',
    status,
    order: 1024,
    version: 1,
  }) as OrganizationItem

describe('useQuickAdd', () => {
  it('passes a one-time override then goes back to the prefix of the list', async () => {
    const created = item('jwt-item', 'Not started')
    const create = vi.spyOn(api, 'createOrganizationItem').mockResolvedValue(created)
    const quickAdd = useQuickAdd({
      list: () => ({ id: 'list-1', itemPrefix: 'HS' }) as OrganizationList,
      items: ref({ 'list-1': [] }),
      selectedItemId: ref(''),
      actions: {} as ReturnType<typeof useItemActions>,
      notice: ref(''),
    })
    quickAdd.quickAddTitle.value = 'Girdra request'
    quickAdd.quickAddPrefix.value = 'JWT'
    await quickAdd.quickAddItem()
    expect(create).toHaveBeenCalledWith('list-1', 'task', 'Girdra request', undefined, {
      itemPrefix: 'JWT',
    })
    expect(quickAdd.quickAddPrefix.value).toBe('')
    create.mockRestore()
  })

  it('puts the new item at the top of its Board column', async () => {
    const existing = item('existing', 'In progress')
    const created = item('created', 'In progress')
    const items = ref<Record<string, OrganizationItem[]>>({ 'list-1': [existing] })
    const place = vi.fn()
    const actions = {
      create: vi.fn(async () => {
        items.value = { 'list-1': [existing, created] }
        return created
      }),
      place,
    } as unknown as ReturnType<typeof useItemActions>
    const selectedItemId = ref('')
    const quickAdd = useQuickAdd({
      list: () => ({ id: 'list-1' }) as OrganizationList,
      items,
      selectedItemId,
      actions,
      notice: ref(''),
    })

    await quickAdd.addToColumnAtTop('In progress', 'New task')

    expect(actions.create).toHaveBeenCalledWith('list-1', 'New task', 'task', 'In progress')
    expect(place).toHaveBeenCalledWith(created, 'In progress', 0, [existing, created])
    expect(selectedItemId.value).toBe('created')
  })
})
