import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import type { OrganizationList } from '@/lib/api'
import type { MoveDestination } from '@/lib/workspace'
import MoveListDialog from './MoveListDialog.vue'

const list = (extra: Partial<OrganizationList> = {}): OrganizationList => ({
  id: 'l',
  ownerId: 'o',
  name: 'Groceries',
  description: '',
  domain: 'follow_up_list',
  icon: '',
  color: '',
  visibility: 'private',
  commands: [],
  version: 1,
  ...extra,
})
const destinations: MoveDestination[] = [
  { key: 'home', label: 'Home', spaceId: 'home', folderId: '' },
  { key: 'purchases', label: 'Home / Purchases', spaceId: 'home', folderId: 'purchases' },
  { key: 'dev', label: 'Dev', spaceId: 'dev', folderId: '' },
]
let wrapper: ReturnType<typeof mount<typeof MoveListDialog>> | undefined
afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.body.innerHTML = ''
})
const mountDialog = (props: Partial<InstanceType<typeof MoveListDialog>['$props']> = {}) => {
  wrapper = mount(MoveListDialog, {
    props: { open: true, list: list({ spaceId: 'home' }), destinations, ...props },
    attachTo: document.body,
  })
  return wrapper
}
const $ = <T extends Element>(selector: string) => document.body.querySelector<T>(selector)!
const choose = async (key: string) => {
  $<HTMLInputElement>(`input[value="${key}"]`).click()
  await wrapper!.vm.$nextTick()
}

describe('MoveListDialog', () => {
  it('names the list and offers each destination', () => {
    mountDialog()
    expect($('[role="dialog"]').getAttribute('aria-label')).toBe('Move Groceries')
    expect(
      [...document.body.querySelectorAll('[role="radiogroup"] label')].map((label) =>
        label.textContent?.trim(),
      ),
    ).toEqual(['HomeCurrent', 'Home / Purchases', 'Dev'])
  })

  it('selects the current location and forbids “moving” to the same place', () => {
    mountDialog({ list: list({ spaceId: 'home', folderId: 'purchases' }) })
    expect($<HTMLInputElement>('input[value="purchases"]').checked).toBe(true)
    expect($<HTMLButtonElement>('button[type="submit"]').disabled).toBe(true)
  })

  it('emits the chosen destination', async () => {
    const dialog = mountDialog()
    await choose('dev')
    expect($<HTMLButtonElement>('button[type="submit"]').disabled).toBe(false)
    $('form').dispatchEvent(new Event('submit', { cancelable: true }))
    await dialog.vm.$nextTick()
    expect(dialog.emitted('move')).toEqual([[destinations[2]]])
  })

  it('emits nothing while the destination is the current one', async () => {
    const dialog = mountDialog()
    $('form').dispatchEvent(new Event('submit', { cancelable: true }))
    await dialog.vm.$nextTick()
    expect(dialog.emitted('move')).toBeUndefined()
  })

  it('tells that there is no destination', () => {
    mountDialog({ destinations: [] })
    expect(document.body.textContent).toContain('No spaces available')
  })

  it('shows that the move is in progress', async () => {
    mountDialog({ busy: true })
    await choose('dev')
    expect($<HTMLButtonElement>('button[type="submit"]').disabled).toBe(true)
    expect(document.body.textContent).toContain('Moving…')
  })
})
