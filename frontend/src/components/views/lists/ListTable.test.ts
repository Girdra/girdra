import { mount } from '@vue/test-utils'
import { computed, ref } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { LIST_CONTEXT_KEY, type ListContext } from '@/composables/useListContext'
import type { OrganizationItem } from '@/lib/api'
import ListTable from './ListTable.vue'

const item = (id: string, extra: Partial<OrganizationItem> = {}): OrganizationItem => ({
  id,
  listId: 'l',
  type: 'task',
  title: `Tâche ${id}`,
  description: '',
  status: 'À faire',
  order: 1,
  version: 1,
  ...extra,
})

function mountTable(props: Record<string, unknown> = {}) {
  const context = {
    editable: () => true,
    statuses: computed(() => [{ id: '1', name: 'À faire', group: 'active' as const }]),
    fields: computed(() => []),
    selectedItemId: ref(''),
    renamingId: ref(''),
    pickingDueId: ref(''),
    endEdit: vi.fn(),
    open: vi.fn(),
    rename: vi.fn(),
    setStatus: vi.fn(),
    setDueDay: vi.fn(),
    changeField: vi.fn(),
    invalidField: vi.fn(),
    menuFor: () => [],
    runMenu: vi.fn(),
  } as unknown as ListContext
  return mount(ListTable, {
    props: {
      items: [item('a'), item('b', { type: 'bug' })],
      columns: ['title', 'type', 'status'],
      columnIds: ['title', 'type', 'status'],
      fieldById: new Map(),
      columnLabel: (column: string) =>
        ({ title: 'Titre', type: 'Type', status: 'Statut' })[column] ?? column,
      readonly: false,
      sorts: [],
      ...props,
    },
    global: {
      provide: { [LIST_CONTEXT_KEY as unknown as string]: context },
      stubs: { RouterLink: { template: '<a><slot /></a>' } },
    },
  })
}

describe('ListTable', () => {
  it('affiche l’identifiant copiable avant le titre', () => {
    const wrapper = mountTable({ items: [item('a', { publicId: 'HS-394' })] })
    const id = wrapper.get('button[aria-label="Copier l’identifiant HS-394"]')
    expect(id.element.parentElement?.textContent?.indexOf('HS-394')).toBeLessThan(
      id.element.parentElement?.textContent?.indexOf('Tâche a') ?? 0,
    )
  })

  it('annonce l’état de tri de chaque colonne', () => {
    const wrapper = mountTable({ sorts: [{ field: 'title', direction: 'desc' }] })
    const headers = wrapper.findAll('th[aria-sort]')
    expect(headers.map((header) => header.attributes('aria-sort'))).toEqual([
      'descending',
      'none',
      'none',
    ])
  })

  it('demande un tri au clic sur un en-tête', async () => {
    const wrapper = mountTable()
    await wrapper.get('button[aria-label="Trier par Statut"]').trigger('click')
    expect(wrapper.emitted('sort')).toEqual([['status']])
  })

  it('affiche les totaux serveur et la moyenne des colonnes monétaires', () => {
    const wrapper = mountTable({
      columns: ['title', 'field:price'],
      columnIds: ['title', 'field:price'],
      fieldById: new Map([['price', { id: 'price', name: 'Prix', type: 'amount' }]]),
      columnLabel: (column: string) => (column === 'field:price' ? 'Prix' : 'Titre'),
      totals: { 'field:price': { sumCents: 12_350, averageCents: 6_175, count: 2 } },
      groupTotals: {
        'En cours': { 'field:price': { sumCents: 12_350, averageCents: 6_175, count: 2 } },
      },
    })
    expect(wrapper.find('tfoot').text()).toContain('123,50')
    expect(wrapper.find('tfoot').text()).toContain('Moy. 61,75')
    expect(wrapper.find('tfoot').text()).toContain('Groupe : En cours')
  })

  it('répartit la largeur selon les colonnes visibles et donne plus de place au titre', () => {
    const wrapper = mountTable({ columns: ['title', 'status', 'dueAt', 'type'] })
    const headers = wrapper.findAll('thead th[aria-sort]')
    const widths = headers.map((header) => header.attributes('style'))
    // Selon l'environnement CSS, calc() est conservé tel quel ou simplifié en pourcentage.
    const share = (style: string | undefined) => {
      const factor = style?.match(/calc\(([\d.]+)\s*\*/)?.[1]
      if (factor) return Number(factor)
      return Number(style?.match(/calc\(([\d.]+)%/)?.[1]) / 100
    }
    expect(share(widths[0])).toBeCloseTo(0.4)
    expect(widths.slice(1).map(share)).toEqual([0.2, 0.2, 0.2].map((v) => expect.closeTo(v)))
  })

  it('montre le type de chaque élément et n’offre l’ajout de champ que sur une liste modifiable', async () => {
    const wrapper = mountTable()
    expect(wrapper.findAll('tbody tr').length).toBe(2)
    expect(wrapper.text()).toContain('bug')
    await wrapper.get('button[aria-label="Ajouter un champ"]').trigger('click')
    expect(wrapper.emitted('addField')).toHaveLength(1)
    const readonly = mountTable({ readonly: true })
    expect(readonly.find('button[aria-label="Ajouter un champ"]').exists()).toBe(false)
  })

  it('ne monte qu’une fenêtre de lignes et affiche la suite à la demande', async () => {
    const items = Array.from({ length: 230 }, (_, index) => item(`t${index}`))
    const wrapper = mountTable({ items })

    expect(wrapper.findAll('tbody tr')).toHaveLength(101)
    const more = wrapper.get('tbody tr:last-child button')
    expect(more.text()).toContain('Afficher 130 de plus')

    await more.trigger('click')

    expect(wrapper.findAll('tbody tr')).toHaveLength(230)
  })
})
