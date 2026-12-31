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
  it('transmet une surcharge ponctuelle puis revient au préfixe de la liste', async () => {
    const created = item('jwt-item', 'Non commencé')
    const create = vi.spyOn(api, 'createOrganizationItem').mockResolvedValue(created)
    const quickAdd = useQuickAdd({
      list: () => ({ id: 'list-1', itemPrefix: 'HS' }) as OrganizationList,
      items: ref({ 'list-1': [] }),
      selectedItemId: ref(''),
      actions: {} as ReturnType<typeof useItemActions>,
      notice: ref(''),
    })
    quickAdd.quickAddTitle.value = 'Demande Girdra'
    quickAdd.quickAddPrefix.value = 'JWT'
    await quickAdd.quickAddItem()
    expect(create).toHaveBeenCalledWith('list-1', 'task', 'Demande Girdra', undefined, {
      itemPrefix: 'JWT',
    })
    expect(quickAdd.quickAddPrefix.value).toBe('')
    create.mockRestore()
  })

  it('place le nouvel item en tête de sa colonne Board', async () => {
    const existing = item('existing', 'En cours')
    const created = item('created', 'En cours')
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

    await quickAdd.addToColumnAtTop('En cours', 'Nouvelle tâche')

    expect(actions.create).toHaveBeenCalledWith('list-1', 'Nouvelle tâche', 'task', 'En cours')
    expect(place).toHaveBeenCalledWith(created, 'En cours', 0, [existing, created])
    expect(selectedItemId.value).toBe('created')
  })
})
