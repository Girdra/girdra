import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import type { OrganizationItem } from '@/lib/api'
import { parentChoices } from '@/lib/hierarchy'
import ParentDialog from './ParentDialog.vue'

const item = (id: string, parentId?: string): OrganizationItem => ({
  id,
  listId: 'l1',
  type: 'task',
  title: `Tâche ${id}`,
  description: '',
  status: '',
  order: 1,
  version: 1,
  ...(parentId ? { parentId } : {}),
})
const items = [item('a'), item('b', 'a'), item('c', 'b'), item('d')]

const mountDialog = (target = items[0]!) =>
  mount(ParentDialog, {
    props: { open: true, item: target, choices: parentChoices(items, target) },
    attachTo: document.body,
  })
const body = () => document.body

describe('ParentDialog', () => {
  it('montre les choix qui créeraient un cycle désactivés, avec leur raison', () => {
    const wrapper = mountDialog()
    const radios = [...body().querySelectorAll<HTMLInputElement>('input[name="parent"]')]
    expect(radios.map((radio) => radio.disabled)).toEqual([false, true, true, true, false])
    expect(body().textContent).toContain('créerait un cycle')
    wrapper.unmount()
  })

  it('annonce le niveau et le chemin du futur parent', async () => {
    const wrapper = mountDialog(items[3]!)
    const radio = body().querySelector<HTMLInputElement>('input[value="c"]')!
    radio.click()
    radio.dispatchEvent(new Event('change', { bubbles: true }))
    await wrapper.vm.$nextTick()
    expect(body().querySelector('[role="status"]')?.textContent).toContain(
      'Niveau 3, sous Tâche a › Tâche b › Tâche c.',
    )
    wrapper.unmount()
  })

  it('filtre les choix quand la liste est longue', async () => {
    const many = Array.from({ length: 10 }, (_, index) => item(`n${index}`))
    const wrapper = mount(ParentDialog, {
      props: { open: true, item: many[0]!, choices: parentChoices(many, many[0]!) },
      attachTo: document.body,
    })
    const search = body().querySelector<HTMLInputElement>('input[type="search"]')!
    search.value = 'n7'
    search.dispatchEvent(new Event('input', { bubbles: true }))
    await wrapper.vm.$nextTick()
    expect(body().querySelectorAll('input[name="parent"]')).toHaveLength(2)
    wrapper.unmount()
  })
})
