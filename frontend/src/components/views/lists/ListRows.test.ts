import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { computed, ref } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { LIST_CONTEXT_KEY, type ListContext } from '@/composables/useListContext'
import type { OrganizationItem } from '@/lib/api'
import { groupItems } from '@/lib/listViews'
import ListRows from './ListRows.vue'

afterEach(() => {
  document.body.innerHTML = ''
})
// Démonte avant que le DOM soit vidé : les minuteurs de repli ne retouchent pas un arbre détaché.
enableAutoUnmount(afterEach)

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
// parent ─ enfant ─ petit-enfant ; autre
const all = [
  item('p', { isParent: true }),
  item('c', { parentId: 'p', depth: 1, isParent: true }),
  item('g', { parentId: 'c', depth: 2 }),
  item('o', { status: 'Terminé' }),
]
const statuses = [
  { id: '1', name: 'À faire', group: 'active' as const },
  { id: '2', name: 'Terminé', group: 'done' as const },
]

let grabbed = ref<{ target?: string } | null>(null)

function mountRows(props: Record<string, unknown> = {}, context: Partial<ListContext> = {}) {
  grabbed = ref<{ target?: string } | null>(null)
  const sortable = {
    announcement: ref(''),
    grabbed,
    zoneProps: () => ({}),
    itemProps: (id: string) => ({ 'data-dnd-id': id }),
    indicatorAt: () => false,
    isChildTarget: (id: string) => grabbed.value?.target === id,
  }
  const ctx: ListContext = {
    editable: () => true,
    statuses: computed(() => statuses),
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
    ...context,
  }
  return mount(ListRows, {
    attachTo: document.body,
    props: {
      groups: groupItems(all, 'status', {
        statusOrder: ['À faire', 'Terminé'],
        includeStatuses: ['À faire', 'Terminé'],
      }),
      all,
      sortable,
      columnIds: ['title', 'status', 'dueAt'],
      density: 'comfortable',
      groupBy: 'status',
      childrenMode: 'separate',
      fieldColumns: [],
      emptyMessage: 'Aucun élément.',
      selected: new Set<string>(),
      canAdd: true,
      ...props,
    },
    global: {
      provide: { [LIST_CONTEXT_KEY as unknown as string]: ctx },
      stubs: { RouterLink: { template: '<a><slot /></a>' } },
    },
  })
}
describe('ListRows', () => {
  it('affiche les totaux et les sous-totaux serveur dans la vue Liste', () => {
    const wrapper = mountRows({
      amountColumnIds: ['field:price'],
      fieldColumns: [{ id: 'price', name: 'Montant', type: 'amount' }],
      totals: { 'field:price': { sumCents: 12_350, averageCents: 6_175, count: 2 } },
      groupTotals: {
        'À faire': { 'field:price': { sumCents: 12_350, averageCents: 6_175, count: 2 } },
      },
    })
    const footer = wrapper.get('[aria-label="Totaux financiers de la vue"]')
    expect(footer.text()).toContain('Totaux de la vue')
    expect(footer.text()).toContain('123,50')
    expect(footer.text()).toContain('À faire')
    wrapper.unmount()
  })

  it('indique le nombre de pièces jointes sur une ligne', () => {
    const wrapper = mountRows({ attachmentCounts: { p: 1 } })
    expect(wrapper.find('[aria-label="1 pièce jointe"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('affiche l’identifiant immuable avant le titre et le copie au clic', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } })
    const wrapper = mountRows({
      all: [item('p', { publicId: 'HS-394' })],
      groups: groupItems([item('p', { publicId: 'HS-394' })], 'status'),
    })
    const id = wrapper.get('button[aria-label="Copier l’identifiant HS-394"]')
    expect(id.element.parentElement?.textContent?.indexOf('HS-394')).toBeLessThan(
      id.element.parentElement?.textContent?.indexOf('Tâche p') ?? 0,
    )
    await id.trigger('click')
    expect(writeText).toHaveBeenCalledWith('HS-394')
  })

  it('groupe par statut avec le nombre d’éléments, et replie un groupe', async () => {
    const wrapper = mountRows()
    const toggle = wrapper.get('h4 button[aria-expanded]')
    expect(toggle.text()).toContain('À faire')
    expect(toggle.text()).toContain('3')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    await toggle.trigger('click')
    expect(wrapper.get('h4 button[aria-expanded]').attributes('aria-expanded')).toBe('false')
    expect(wrapper.findAll('ul')[0]!.attributes('style')).toContain('display: none')
  })

  it('replie automatiquement les groupes vides tout en laissant leur ajout accessible', async () => {
    const wrapper = mountRows({
      groups: groupItems(all, 'status', {
        statusOrder: ['À faire', 'Terminé', 'Vide'],
        includeStatuses: ['À faire', 'Terminé', 'Vide'],
      }),
    })
    const empty = wrapper
      .findAll('h4 button[aria-expanded]')
      .find((button) => button.text().includes('Vide'))!
    expect(empty.attributes('aria-expanded')).toBe('false')
    expect(empty.element.closest('h4')?.nextElementSibling?.getAttribute('style')).toContain(
      'display: none',
    )
    await empty.trigger('click')
    expect(empty.attributes('aria-expanded')).toBe('true')
    expect(
      wrapper.findAll('button:has(.sr-only)').find((button) => button.text().includes('dans Vide')),
    ).toBeTruthy()
  })

  it('affiche le parent, le compteur d’enfants et l’indentation en lignes séparées', () => {
    const wrapper = mountRows()
    expect(wrapper.text()).toContain('↳ Tâche p')
    expect(wrapper.get('[aria-label="1 sous-élément"]').text()).toBe('1')
    expect(
      wrapper
        .get('[aria-label="Titre de Tâche g : Tâche g. Modifier"]')
        .element.closest('span[style]')
        ?.getAttribute('style'),
    ).toContain('40px')
  })

  it('range les enfants sous leur parent en mode arbre et les replie', async () => {
    const wrapper = mountRows({ childrenMode: 'tree' })
    const fold = (title: string) =>
      wrapper.get(`button[aria-label$="les sous-éléments de ${title}"]`)
    expect(fold('Tâche p').attributes('aria-expanded')).toBe('true')
    expect(wrapper.find('[aria-label^="Titre de Tâche g"]').exists()).toBe(true)
    await fold('Tâche p').trigger('click')
    expect(wrapper.find('[aria-label^="Titre de Tâche c"]').exists()).toBe(false)
    expect(fold('Tâche p').attributes('aria-expanded')).toBe('false')
  })

  it('lie le glisser-déposer à chaque ligne, quel que soit le mode des enfants', () => {
    for (const childrenMode of ['separate', 'roots', 'grouped', 'tree']) {
      const wrapper = mountRows({ childrenMode })
      expect(wrapper.find('li[data-dnd-id="o"]').exists()).toBe(true)
      wrapper.unmount()
    }
  })

  it('montre le futur enfant : surbrillance, retrait d’un niveau et libellé', async () => {
    const wrapper = mountRows({ childrenMode: 'tree' })
    expect(wrapper.find('[data-testid="child-drop-preview"]').exists()).toBe(false)
    grabbed.value = { target: 'c' }
    await flushPromises()
    const preview = wrapper.get('[data-testid="child-drop-preview"]')
    expect(preview.attributes('aria-hidden')).toBe('true')
    expect(preview.text()).toContain('Sous-élément')
    // « c » est au niveau 1 : le futur enfant s'aligne au niveau 2 (40 + 2 × 20).
    expect(preview.attributes('style')).toContain('left: 80px')
    expect(preview.element.closest('li')?.getAttribute('data-dnd-id')).toBe('c')
    wrapper.unmount()
  })

  describe('survol d’un parent replié pendant le glissement', () => {
    afterEach(() => vi.useRealTimers())
    const folded = async (childrenMode: string) => {
      vi.useFakeTimers()
      const wrapper = mountRows({ childrenMode })
      await wrapper.get('button[aria-label$="les sous-éléments de Tâche p"]').trigger('click')
      expect(wrapper.find('[aria-label^="Titre de Tâche c"]').exists()).toBe(false)
      return wrapper
    }

    it('le déplie après 500 ms en mode arbre', async () => {
      const wrapper = await folded('tree')
      grabbed.value = { target: 'p' }
      await flushPromises()
      vi.advanceTimersByTime(499)
      await flushPromises()
      expect(wrapper.find('[aria-label^="Titre de Tâche c"]').exists()).toBe(false)
      vi.advanceTimersByTime(1)
      await flushPromises()
      expect(wrapper.find('[aria-label^="Titre de Tâche c"]').exists()).toBe(true)
      wrapper.unmount()
    })

    it('ne le déplie pas si le pointeur le quitte avant le délai', async () => {
      const wrapper = await folded('tree')
      grabbed.value = { target: 'p' }
      await flushPromises()
      vi.advanceTimersByTime(300)
      grabbed.value = { target: 'o' }
      await flushPromises()
      vi.advanceTimersByTime(1000)
      await flushPromises()
      expect(wrapper.find('[aria-label^="Titre de Tâche c"]').exists()).toBe(false)
      wrapper.unmount()
    })
  })

  it('ne montre que les racines en mode « racine seule »', () => {
    const wrapper = mountRows({ childrenMode: 'roots' })
    expect(wrapper.find('[aria-label^="Titre de Tâche c"]').exists()).toBe(false)
    expect(wrapper.find('[aria-label^="Titre de Tâche p"]').exists()).toBe(true)
    expect(wrapper.get('[aria-label="1 sous-élément"]')).toBeTruthy()
  })

  it('signale la sélection multiple, avec la touche Maj pour une plage', async () => {
    const wrapper = mountRows({ selected: new Set(['o']) })
    const box = wrapper.get('input[aria-label="Sélectionner Tâche c"]')
    await box.trigger('click')
    await box.trigger('click', { shiftKey: true })
    expect(wrapper.emitted('select')).toEqual([
      ['c', false],
      ['c', true],
    ])
    expect(
      (wrapper.get('input[aria-label="Sélectionner Tâche o"]').element as HTMLInputElement).checked,
    ).toBe(true)
  })

  it('n’offre pas de sélection pour un élément non modifiable', () => {
    const wrapper = mountRows({}, { editable: (entry) => entry.id !== 'o' })
    expect(wrapper.find('input[aria-label="Sélectionner Tâche o"]').exists()).toBe(false)
  })

  it('ajoute un élément dans un groupe, puis annule avec Échap', async () => {
    const wrapper = mountRows()
    await wrapper.get('button:has(.sr-only)').trigger('click')
    await flushPromises()
    const input = wrapper.get('input[data-add-input]')
    await input.setValue('  Peindre  ')
    await wrapper.get('form').trigger('submit')
    expect(wrapper.emitted('add')).toEqual([['À faire', 'Peindre']])
    await wrapper.get('input[data-add-input]').trigger('keydown', { key: 'Escape' })
    expect(wrapper.find('input[data-add-input]').exists()).toBe(false)
  })

  it('masque l’ajout pour une liste de projection', () => {
    expect(mountRows({ canAdd: false }).find('button:has(.sr-only)').exists()).toBe(false)
  })

  describe('rendu limité', () => {
    const many = Array.from({ length: 130 }, (_, index) => item(`m${index}`, { order: index }))
    const rowsOf = (wrapper: ReturnType<typeof mountRows>) =>
      wrapper.findAll('li[data-dnd-id], li[class*="min-h-11"]')

    it('ne monte qu’une fenêtre de lignes et propose d’afficher la suite', async () => {
      const wrapper = mountRows({ groups: groupItems(many, ''), all: many })

      expect(rowsOf(wrapper)).toHaveLength(100)
      const more = wrapper.get('button:not([aria-expanded])[class*="text-left"]')
      expect(more.text()).toContain('Afficher 30 de plus')
      expect(more.text()).toContain('30 restants')

      await more.trigger('click')

      expect(rowsOf(wrapper)).toHaveLength(130)
      wrapper.unmount()
    })

    it('garde monté l’élément ouvert même au-delà de la fenêtre', () => {
      const wrapper = mountRows(
        { groups: groupItems(many, ''), all: many },
        { selectedItemId: ref('m125') },
      )

      expect(rowsOf(wrapper)).toHaveLength(101)
      expect(wrapper.text()).toContain('Tâche m125')
      wrapper.unmount()
    })

    it('ne monte aucune ligne d’un groupe replié mais garde son compteur', async () => {
      const wrapper = mountRows()
      expect(wrapper.text()).toContain('Tâche p')

      await wrapper.get('button[aria-expanded="true"]').trigger('click')
      await new Promise((resolve) => setTimeout(resolve, 300))

      expect(wrapper.text()).not.toContain('Tâche p')
      expect(wrapper.get('button[aria-expanded="false"]').text()).toContain('3')
      wrapper.unmount()
    })
  })
})
