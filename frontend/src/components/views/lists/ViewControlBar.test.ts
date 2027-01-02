import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import SelectField from '@/components/ds/SelectField.vue'
import { defaultViewState, type ViewState } from '@/lib/listViews'
import ViewControlBar from './ViewControlBar.vue'

type Props = InstanceType<typeof ViewControlBar>['$props']
let wrapper: ReturnType<typeof mount<typeof ViewControlBar>> | undefined
afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.body.innerHTML = ''
})
// The panels are rendered in a portal of the body.
const body = () => new DOMWrapper(document.body)
const settle = async () => {
  await flushPromises()
  await new Promise((resolve) => setTimeout(resolve, 20))
}

const mountBar = (props: Partial<Props> = {}, slots: Record<string, string> = {}) => {
  wrapper = mount(ViewControlBar, {
    props: {
      state: defaultViewState('table'),
      search: '',
      statuses: ['to buy', 'completed'],
      types: ['task'],
      dirty: false,
      canSave: true,
      isProtected: false,
      autosave: false,
      ...props,
    },
    slots,
    attachTo: document.body,
  })
  return wrapper
}
const lastState = (bar: ReturnType<typeof mountBar>) =>
  bar.emitted<[ViewState]>('update:state')!.at(-1)![0]
/**
 * Button of a panel: its visible name starts with `label` (the label is not repeated in an
 * aria-label).
 */
const triggerEl = (label: string) =>
  [...document.body.querySelectorAll('button')].find((button) =>
    button.textContent?.trim().startsWith(label),
  )
const open = async (_bar: ReturnType<typeof mountBar>, label: string) => {
  triggerEl(label)!.click()
  await settle()
}
/** Dropdown list of the design system, by its accessible name (no native `<select>`). */
const select = (bar: ReturnType<typeof mountBar>, label: string) =>
  bar.findAllComponents(SelectField).find((field) => field.props('ariaLabel') === label)!
const choose = async (bar: ReturnType<typeof mountBar>, label: string, value: string) => {
  select(bar, label).vm.$emit('update:modelValue', value)
  await settle()
}
const options = (bar: ReturnType<typeof mountBar>, label: string) =>
  select(bar, label).props('options') as Array<{ value: string; label: string }>
const optionValues = (bar: ReturnType<typeof mountBar>, label: string) =>
  options(bar, label).map((option) => option.value)
const optionLabels = (bar: ReturnType<typeof mountBar>, label: string) =>
  options(bar, label).map((option) => option.label)
/** Checkbox of the design system (`role="checkbox"`) whose label contains `text`. */
const checkboxes = () => [...document.body.querySelectorAll<HTMLElement>('[role="checkbox"]')]
const checkbox = (text: string) =>
  checkboxes().find((box) => box.closest('label')?.textContent?.includes(text))!
const radio = (value: string) =>
  document.body.querySelector<HTMLElement>(`[role="radio"][value="${value}"]`)!
const click = async (element: HTMLElement) => {
  element.click()
  await settle()
}

describe('ViewControlBar', () => {
  it('exposes the Group, Columns, Filter, Sort, Customize and search controls', () => {
    const bar = mountBar({ state: defaultViewState('list') })
    for (const label of ['Group', 'Columns', 'Filter', 'Sort', 'Customize'])
      expect(triggerEl(label)).toBeTruthy()
    expect(bar.get('[role="toolbar"]').attributes('aria-label')).toBe('View controls')
    expect(body().find('input[placeholder="Search"]').exists()).toBe(true)
  })

  it('puts the GitHub panel in the control bar of the view', () => {
    const bar = mountBar({}, { leading: '<span data-testid="github-workflows">Actions</span>' })
    expect(bar.get('[role="toolbar"]').find('[data-testid="github-workflows"]').exists()).toBe(true)
  })

  it('emits the typed search', async () => {
    const bar = mountBar()
    await body().get('input[placeholder="Search"]').setValue('sofa')
    expect(bar.emitted('update:search')).toEqual([['sofa']])
  })

  it('changes the grouping', async () => {
    const bar = mountBar({ state: defaultViewState('list') })
    await open(bar, 'Group')
    await click(radio('type'))
    expect(lastState(bar).groupBy).toBe('type')
    await click(radio('none'))
    expect(lastState(bar).groupBy).toBe('')
  })

  it('only offers Group, the density and the sub-items', async () => {
    mountBar({ state: defaultViewState('board') })
    expect(triggerEl('Group')).toBeUndefined()
    await open(undefined as never, 'Customize')
    expect(body().text()).not.toContain('Density')
    expect(body().text()).not.toContain('Sub-items')
    expect(body().text()).toContain('Hide done or closed items')
  })

  it('sets the status columns of the Board, never all hidden', async () => {
    const bar = mountBar({
      state: defaultViewState('board'),
      listStatuses: ['To do', 'In progress', 'Done'],
    })
    await open(bar, 'Customize')
    await click(checkbox('Done'))
    expect(lastState(bar).visibleStatuses).toEqual(['To do', 'In progress'])
    await bar.setProps({
      state: { ...defaultViewState('board'), visibleStatuses: ['In progress'] },
    })
    expect(checkbox('In progress').getAttribute('data-disabled')).not.toBeNull()
    await click(checkbox('Show empty columns'))
    expect(lastState(bar).showEmptyColumns).toBe(true)
  })

  it('removes and adds a column while keeping the order, never the last one', async () => {
    const bar = mountBar({
      state: { ...defaultViewState('table'), columns: ['title', 'status', 'dueAt'] },
    })
    await open(bar, 'Columns')
    expect(body().find('input[type="checkbox"]').exists()).toBe(false)
    await click(checkboxes()[1]!)
    expect(lastState(bar).columns).toEqual(['title', 'dueAt'])
    await bar.setProps({ state: { ...defaultViewState('table'), columns: ['title', 'dueAt'] } })
    await click(checkboxes()[3]!)
    expect(lastState(bar).columns).toEqual(['title', 'dueAt', 'type'])
    await bar.setProps({ state: { ...defaultViewState('table'), columns: ['title'] } })
    expect(checkboxes()[0]!.hasAttribute('disabled')).toBe(true)
  })

  it('adds then sets a status filter with several values', async () => {
    const bar = mountBar()
    await open(bar, 'Filter')
    await body()
      .findAll('button')
      .find((button) => button.text().includes('Add a filter'))!
      .trigger('click')
    expect(lastState(bar).filters).toEqual([{ field: 'title', operator: 'contains', values: [''] }])
    await bar.setProps({
      state: {
        ...defaultViewState('table'),
        filters: [{ field: 'title', operator: 'contains', values: [''] }],
      },
    })
    expect(body().find('select').exists()).toBe(false)
    await choose(bar, 'Field of filter 1', 'status')
    expect(lastState(bar).filters).toEqual([{ field: 'status', operator: 'in', values: [] }])
    await bar.setProps({
      state: {
        ...defaultViewState('table'),
        filters: [{ field: 'status', operator: 'in', values: [] }],
      },
    })
    expect(checkboxes()).toHaveLength(2)
    await click(checkbox('completed'))
    expect(lastState(bar).filters[0]!.values).toEqual(['completed'])
  })

  it('offers date operators and hides the value for “is empty”', async () => {
    const filters = [{ field: 'dueAt', operator: 'before', values: ['2026-01-01'] }]
    const bar = mountBar({ state: { ...defaultViewState('table'), filters } })
    await open(bar, 'Filter')
    expect(body().find('input[placeholder="mm/dd/yyyy"]').exists()).toBe(true)
    expect(optionLabels(bar, 'Operator of filter 1')).toEqual([
      'before',
      'on',
      'after',
      'is empty',
      'is set',
    ])
    // Going from “before” to “after” keeps the date that was entered.
    await choose(bar, 'Operator of filter 1', 'after')
    expect(lastState(bar).filters).toEqual([
      { field: 'dueAt', operator: 'after', values: ['2026-01-01'] },
    ])
    await bar.setProps({
      state: {
        ...defaultViewState('table'),
        filters: [{ field: 'dueAt', operator: 'empty', values: [] }],
      },
    })
    expect(body().find('input[placeholder="mm/dd/yyyy"]').exists()).toBe(false)
  })

  it('combines several filters with AND or OR, without offering the logic for a single filter', async () => {
    const filters = [
      { field: 'status', operator: 'in', values: ['In progress'] },
      { field: 'completedAt', operator: 'older-than-days', values: ['3'] },
    ]
    const bar = mountBar({
      state: { ...defaultViewState('table'), filters },
    })
    await open(bar, 'Filter')

    expect(optionLabels(bar, 'Combine the filters')).toEqual([
      'All conditions (AND)',
      'At least one condition (OR)',
    ])
    await choose(bar, 'Combine the filters', 'or')
    expect(lastState(bar).filterLogic).toBe('or')

    await bar.setProps({ state: { ...defaultViewState('table'), filters: [filters[0]!] } })
    expect(
      bar
        .findAllComponents(SelectField)
        .some((field) => field.props('ariaLabel') === 'Combine the filters'),
    ).toBe(false)
  })

  it('limits the nesting of groups and keeps the conditions editable in each parenthesis', async () => {
    const bar = mountBar()
    await open(bar, 'Filter')
    const addGroup = (container: DOMWrapper<Element>) =>
      container
        .findAll('button')
        .filter((button) => button.text().includes('Add a group'))
        .at(-1)!

    await addGroup(body()).trigger('click')
    await settle()
    await bar.setProps({ state: lastState(bar) })
    const firstGroup = body().find('[aria-label="Condition group, level 1"]')
    expect(firstGroup.exists()).toBe(true)
    await addGroup(firstGroup).trigger('click')
    await settle()
    await bar.setProps({ state: lastState(bar) })
    const secondGroup = body().find('[aria-label="Condition group, level 2"]')
    await addGroup(secondGroup).trigger('click')
    await settle()
    await bar.setProps({ state: lastState(bar) })
    const thirdGroup = body().find('[aria-label="Condition group, level 3"]')
    expect(thirdGroup.exists()).toBe(true)
    expect(addGroup(thirdGroup).attributes('disabled')).toBeDefined()

    const addCondition = thirdGroup
      .findAll('button')
      .find((button) => button.text().includes('Add a condition'))!
    await addCondition.trigger('click')
    expect(lastState(bar).filterExpression.children).toHaveLength(1)
    expect(lastState(bar).filters).toEqual([{ field: 'title', operator: 'contains', values: [''] }])
  })

  it('offers relative thresholds for the completion date with a whole number of days', async () => {
    const filters = [{ field: 'completedAt', operator: 'before', values: ['2026-01-01'] }]
    const bar = mountBar({ state: { ...defaultViewState('table'), filters } })
    await open(bar, 'Filter')
    expect(body().find('input[placeholder="mm/dd/yyyy"]').exists()).toBe(true)
    expect(optionLabels(bar, 'Operator of filter 1')).toEqual([
      'before',
      'after',
      'more days ago than',
      'fewer days ago than',
    ])
    await choose(bar, 'Operator of filter 1', 'older-than-days')
    expect(lastState(bar).filters[0]!.values).toEqual([])
    await bar.setProps({
      state: {
        ...defaultViewState('table'),
        filters: [{ field: 'completedAt', operator: 'older-than-days', values: ['3'] }],
      },
    })
    const days = body().find('input[type="number"]')
    expect(days.attributes('min')).toBe('0')
    expect(days.attributes('max')).toBe('36500')
    expect(days.attributes('step')).toBe('1')
  })

  it('removes a filter, clears everything and stops at 8 filters', async () => {
    const filters = Array.from({ length: 8 }, () => ({
      field: 'title',
      operator: 'contains',
      values: ['x'],
    }))
    const bar = mountBar({ state: { ...defaultViewState('table'), filters } })
    await open(bar, 'Filter')
    expect(
      body()
        .findAll('button')
        .find((button) => button.text().includes('Add a filter'))!
        .attributes('disabled'),
    ).toBeDefined()
    await body().get('button[aria-label="Delete filter 3"]').trigger('click')
    expect(lastState(bar).filters).toHaveLength(7)
    await body()
      .findAll('button')
      .find((button) => button.text() === 'Clear all')!
      .trigger('click')
    expect(lastState(bar).filters).toEqual([])
  })

  it('adds distinct sorts, up to 3', async () => {
    const bar = mountBar()
    await open(bar, 'Sort')
    await body()
      .findAll('button')
      .find((button) => button.text().includes('Add a sort'))!
      .trigger('click')
    // “Order” is the default sort: the first criterion added is a real field.
    expect(lastState(bar).sorts).toEqual([{ field: 'title', direction: 'asc' }])
    const sorts = [
      { field: 'status', direction: 'asc' as const },
      { field: 'title', direction: 'asc' as const },
      { field: 'dueAt', direction: 'desc' as const },
    ]
    await bar.setProps({ state: { ...defaultViewState('table'), sorts } })
    expect(
      body()
        .findAll('button')
        .find((button) => button.text().includes('Add a sort'))!
        .attributes('disabled'),
    ).toBeDefined()
    expect(optionValues(bar, 'Field of sort 1')).toEqual([
      'status',
      'type',
      'publicId',
      'portalVotes',
    ])
    await choose(bar, 'Direction of sort 2', 'desc')
    expect(lastState(bar).sorts[1]).toEqual({ field: 'title', direction: 'desc' })
    // Changing the field of a criterion keeps its row (and therefore the keyboard focus).
    const row = select(bar, 'Field of sort 1').element
    await choose(bar, 'Field of sort 1', 'type')
    await bar.setProps({
      state: {
        ...defaultViewState('table'),
        sorts: [{ ...sorts[0]!, field: 'type' }, ...sorts.slice(1)],
      },
    })
    expect(select(bar, 'Field of sort 1').element).toBe(row)
    await body().get('button[aria-label="Delete sort 1"]').trigger('click')
    expect(lastState(bar).sorts.map((sort) => sort.field)).toEqual(['title', 'dueAt'])
  })

  it('offers the Girdra id as a sort field', async () => {
    const bar = mountBar()
    await open(bar, 'Sort')
    await body()
      .findAll('button')
      .find((button) => button.text().includes('Add a sort'))!
      .trigger('click')
    await bar.setProps({ state: lastState(bar) })
    await choose(bar, 'Field of sort 1', 'publicId')
    await bar.setProps({ state: lastState(bar) })
    await choose(bar, 'Direction of sort 1', 'desc')
    expect(lastState(bar).sorts).toEqual([{ field: 'publicId', direction: 'desc' }])
  })

  it('changes the density', async () => {
    const bar = mountBar({ state: defaultViewState('list') })
    await open(bar, 'Customize')
    await click(radio('compact'))
    expect(lastState(bar).density).toBe('compact')
  })

  it('sets the display of the sub-items', async () => {
    const bar = mountBar({ state: defaultViewState('list') })
    await open(bar, 'Customize')
    for (const mode of ['separate', 'grouped', 'tree', 'roots']) expect(radio(mode)).toBeTruthy()
    await click(radio('tree'))
    expect(lastState(bar).children).toBe('tree')
    await click(checkbox('Hide'))
    expect(lastState(bar).hideClosed).toBe(true)
  })

  it('shows “Edited view” and “Save” only when the view has changed', async () => {
    const bar = mountBar()
    expect(bar.text()).not.toContain('View changed')
    expect(triggerEl('Save')).toBeUndefined()
    // The options stay reachable, so that autosave can be turned on right away.
    expect(triggerEl('Options')).toBeTruthy()
    await bar.setProps({ dirty: true })
    expect(bar.text()).toContain('View changed')
    await click(triggerEl('Save')!)
    expect(bar.emitted('save')).toHaveLength(1)
  })

  it('shows the state of the automatic saving in place of the button', async () => {
    const bar = mountBar({ dirty: true, autosave: true, autosaveStatus: 'saving' })
    expect(bar.text()).toContain('Saving…')
    expect(bar.text()).not.toContain('View changed')
    expect(triggerEl('Save')).toBeUndefined()
    await bar.setProps({ dirty: false, autosaveStatus: 'saved' })
    expect(bar.text()).toContain('Saved')
    await bar.setProps({ dirty: true, autosaveStatus: 'error' })
    await click(triggerEl('Try again')!)
    expect(bar.emitted('save')).toHaveLength(1)
  })

  it('offers “Save as a new view” when the view cannot be saved', async () => {
    const bar = mountBar({ dirty: true, canSave: false })
    expect(
      body()
        .findAll('button')
        .some((button) => button.text() === 'Save the view'),
    ).toBe(false)
    await body()
      .findAll('button')
      .find((button) => button.text().includes('Save as a new view'))!
      .trigger('click')
    expect(bar.emitted('save-as-new')).toHaveLength(1)
  })

  it('explains the protection in the options menu', async () => {
    const bar = mountBar({ dirty: true, canSave: false, isProtected: true })
    await open(bar, 'Options')
    expect(body().text()).toContain('remove the protection')
    expect(body().text()).not.toContain('Automatic saving')
  })

  it('enables the automatic saving, undoes the changes and saves as a new view', async () => {
    const bar = mountBar({ dirty: true })
    await open(bar, 'Options')
    await click(document.body.querySelector<HTMLElement>('[role="switch"]')!)
    expect(bar.emitted('autosave')).toEqual([[true]])
    await body()
      .findAll('button')
      .find((button) => button.text().includes('Discard the changes'))!
      .trigger('click')
    expect(bar.emitted('revert')).toHaveLength(1)
    await open(bar, 'Options')
    const asNew = body()
      .findAll('button')
      .filter((button) => button.text() === 'Save as a new view')
    await asNew.at(-1)!.trigger('click')
    expect(bar.emitted('save-as-new')).toHaveLength(1)
  })

  it('closes a dialog with Escape', async () => {
    const bar = mountBar({ state: defaultViewState('list') })
    await open(bar, 'Group')
    expect(body().find('[role="dialog"]').exists()).toBe(true)
    await body().get('[role="dialog"]').trigger('keydown', { key: 'Escape' })
    expect(body().find('[role="dialog"]').exists()).toBe(false)
  })

  describe('custom fields, filters and narrow width', () => {
    const priority = {
      id: 'prio',
      listId: 'l',
      name: 'Priority',
      type: 'select',
      options: ['High', 'Low'],
      version: 1,
    }

    it('filters on a custom field of the list, a priority for example', async () => {
      const bar = mountBar({ fields: [priority] })
      await open(bar, 'Filter')
      await body()
        .findAll('button')
        .find((button) => button.text().includes('Add a filter'))!
        .trigger('click')
      await bar.setProps({
        state: {
          ...defaultViewState('table'),
          filters: [{ field: 'title', operator: 'contains', values: [''] }],
        },
      })
      expect(optionLabels(bar, 'Field of filter 1')).toContain('Priority')
      await choose(bar, 'Field of filter 1', 'field:prio')
      expect(lastState(bar).filters).toEqual([{ field: 'field:prio', operator: 'in', values: [] }])
      await bar.setProps({
        state: {
          ...defaultViewState('table'),
          filters: [{ field: 'field:prio', operator: 'in', values: [] }],
        },
      })
      expect(optionLabels(bar, 'Operator of filter 1')).toEqual(['is one of', 'is empty', 'is set'])
      expect(checkboxes()).toHaveLength(2)
      await click(checkbox('High'))
      expect(lastState(bar).filters[0]!.values).toEqual(['High'])
    })

    it('keeps the filters in the menu without showing chips under the bar', () => {
      const filters = [
        { field: 'status', operator: 'in', values: ['to buy'] },
        { field: 'field:prio', operator: 'in', values: ['High', 'Low'] },
        { field: 'title', operator: 'contains', values: [''] },
      ]
      const bar = mountBar({ fields: [priority], state: { ...defaultViewState('table'), filters } })
      expect(bar.find('ul[aria-label="Active filters"]').exists()).toBe(false)
      expect(triggerEl('Filter')!.textContent).toContain('2')
    })

    it('groups columns and density under “More” on narrow screens', async () => {
      mountBar({ state: defaultViewState('list') })
      const more = triggerEl('More')!
      expect(more.classList).toContain('md:hidden')
      expect(triggerEl('Columns')!.classList).toContain('hidden')
      more.click()
      await settle()
      expect(body().text()).toContain('Visible columns')
      expect(body().text()).toContain('Density')
    })

    it('marks the edited view without relying on the color', () => {
      const bar = mountBar({ dirty: true })
      const status = bar.get('[role="status"]')
      expect(status.text()).toContain('View changed')
      expect(status.attributes('title')).toBe('Unsaved changes')
    })
  })
})
