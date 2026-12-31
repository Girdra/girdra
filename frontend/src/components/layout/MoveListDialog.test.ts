import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import type { OrganizationList } from '@/lib/api'
import type { MoveDestination } from '@/lib/workspace'
import MoveListDialog from './MoveListDialog.vue'

const list = (extra: Partial<OrganizationList> = {}): OrganizationList => ({
  id: 'l',
  ownerId: 'o',
  name: 'Courses',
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
  { key: 'home', label: 'Maison', spaceId: 'home', folderId: '' },
  { key: 'achats', label: 'Maison / Achats', spaceId: 'home', folderId: 'achats' },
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
  it('nomme la liste et propose chaque destination', () => {
    mountDialog()
    expect($('[role="dialog"]').getAttribute('aria-label')).toBe('Déplacer Courses')
    expect(
      [...document.body.querySelectorAll('[role="radiogroup"] label')].map((label) =>
        label.textContent?.trim(),
      ),
    ).toEqual(['MaisonActuel', 'Maison / Achats', 'Dev'])
  })

  it('présélectionne l’emplacement actuel et interdit de “déplacer” au même endroit', () => {
    mountDialog({ list: list({ spaceId: 'home', folderId: 'achats' }) })
    expect($<HTMLInputElement>('input[value="achats"]').checked).toBe(true)
    expect($<HTMLButtonElement>('button[type="submit"]').disabled).toBe(true)
  })

  it('émet la destination choisie', async () => {
    const dialog = mountDialog()
    await choose('dev')
    expect($<HTMLButtonElement>('button[type="submit"]').disabled).toBe(false)
    $('form').dispatchEvent(new Event('submit', { cancelable: true }))
    await dialog.vm.$nextTick()
    expect(dialog.emitted('move')).toEqual([[destinations[2]]])
  })

  it('n’émet rien tant que la destination est l’actuelle', async () => {
    const dialog = mountDialog()
    $('form').dispatchEvent(new Event('submit', { cancelable: true }))
    await dialog.vm.$nextTick()
    expect(dialog.emitted('move')).toBeUndefined()
  })

  it('signale l’absence de destination', () => {
    mountDialog({ destinations: [] })
    expect(document.body.textContent).toContain('Aucun espace disponible')
  })

  it('indique le déplacement en cours', async () => {
    mountDialog({ busy: true })
    await choose('dev')
    expect($<HTMLButtonElement>('button[type="submit"]').disabled).toBe(true)
    expect(document.body.textContent).toContain('Déplacement…')
  })
})
