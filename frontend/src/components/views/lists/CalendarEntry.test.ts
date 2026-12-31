import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { LIST_CONTEXT_KEY } from '@/composables/useListContext'
import type { OrganizationItem } from '@/lib/api'
import CalendarEntry from './CalendarEntry.vue'

describe('CalendarEntry', () => {
  const runMenu = vi.fn()
  const global = {
    stubs: { RouterLink: { template: '<a><slot /></a>' } },
    provide: {
      [LIST_CONTEXT_KEY as symbol]: {
        menuFor: () => [{ kind: 'action' as const, id: 'rename', label: 'Rename' }],
        runMenu,
      },
    },
  }
  const item: OrganizationItem = {
    id: 'item-1',
    publicId: 'HS-394',
    listId: 'list-1',
    type: 'task',
    title: 'Fix the window',
    description: '',
    status: 'To do',
    order: 1,
    version: 1,
  }

  it('exposes the “⋯” menu and the same actions on a right click', async () => {
    const wrapper = mount(CalendarEntry, {
      props: { item, kind: 'todo' },
      global,
      attachTo: document.body,
    })
    try {
      expect(wrapper.get('button[aria-label="Actions for the item Fix the window"]')).toBeTruthy()
      wrapper.get('button[title="Fix the window"]').element.dispatchEvent(
        new MouseEvent('contextmenu', {
          bubbles: true,
          cancelable: true,
          clientX: 20,
          clientY: 20,
        }),
      )
      await flushPromises()
      await vi.waitFor(() => expect(document.body.textContent).toContain('Rename'))

      document.body.querySelector<HTMLElement>('[data-entry="rename"]')!.click()
      await vi.waitFor(() => expect(runMenu).toHaveBeenCalledWith(item, 'rename'))
    } finally {
      wrapper.unmount()
      document.body.innerHTML = ''
    }
  })

  it('shows the id to copy before the title', () => {
    const wrapper = mount(CalendarEntry, {
      props: { item, kind: 'todo' },
      global,
    })
    const id = wrapper.get('button[aria-label="Copy the ID HS-394"]')
    expect(id.element.parentElement?.textContent?.indexOf('HS-394')).toBeLessThan(
      id.element.parentElement?.textContent?.indexOf('Fix the window') ?? 0,
    )
  })
})
