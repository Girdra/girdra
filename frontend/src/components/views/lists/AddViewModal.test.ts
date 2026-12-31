import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import type { SavedView } from '@/lib/api'
import AddViewModal from './AddViewModal.vue'

let wrapper: ReturnType<typeof mount<typeof AddViewModal>> | undefined
afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.body.innerHTML = ''
})
const mountModal = async (open = true, templates: SavedView[] = []) => {
  wrapper = mount(AddViewModal, { props: { open: false, templates }, attachTo: document.body })
  await wrapper.setProps({ open })
  return wrapper
}
const $ = <T extends Element>(selector: string) => document.body.querySelector<T>(selector)!

describe('AddViewModal', () => {
  it('propose les modèles de vue et crée la vue depuis le modèle choisi', async () => {
    const template: SavedView = {
      id: 'tpl',
      ownerId: 'o',
      name: 'Board · Girdra',
      domain: 'follow_up_list',
      filters: {},
      sort: '',
      groupBy: '',
      density: 'confortable',
      version: 1,
      location: { level: 'template' },
      configuration: {
        kind: 'board',
        listIds: ['girdra'],
        columns: [],
        filters: [],
        sorts: [],
        density: 'comfortable',
      },
    }
    await mountModal(true, [template])
    expect(document.body.textContent).toContain('Depuis un modèle')
    expect(document.body.textContent).toContain('Modèle · Board')
    const radio = $<HTMLInputElement>('input[value="template:tpl"]')
    radio.checked = true
    radio.dispatchEvent(new Event('change'))
    await wrapper!.vm.$nextTick()
    expect($<HTMLInputElement>('input[maxlength="80"]').value).toBe('Board · Girdra')
    $('form').dispatchEvent(new Event('submit', { cancelable: true }))
    expect(wrapper!.emitted('createFromTemplate')).toEqual([['tpl', 'Board · Girdra', true]])
    expect(wrapper!.emitted('create')).toBeUndefined()
    $<HTMLButtonElement>('button[aria-label="Supprimer le modèle Board · Girdra"]').click()
    expect(wrapper!.emitted('removeTemplate')).toEqual([['tpl']])
  })

  it('montre la section des modèles même vide et permet d’enregistrer la vue actuelle', async () => {
    await mountModal()
    expect(document.body.textContent).toContain('Depuis un modèle')
    expect(document.body.textContent).toContain('Aucun modèle pour l’instant')
    const save = [...document.body.querySelectorAll('button')].find((button) =>
      button.textContent?.includes('Enregistrer la vue actuelle comme modèle'),
    )
    save!.click()
    expect(wrapper!.emitted('saveCurrentAsTemplate')).toEqual([[]])
    expect(wrapper!.emitted('create')).toBeUndefined()
  })

  it('propose les types de vue, Liste préselectionnée et épinglée', async () => {
    await mountModal()
    const labels = [...document.body.querySelectorAll('[role="radiogroup"] label')].map(
      (label) => label.textContent,
    )
    expect(labels).toHaveLength(5)
    expect(labels.join(' ')).toContain('Calendrier')
    expect($<HTMLInputElement>('input[value="list"]').checked).toBe(true)
    expect($<HTMLInputElement>('input[maxlength="80"]').value).toBe('Liste')
    expect($<HTMLInputElement>('input[type="checkbox"]').checked).toBe(true)
  })

  it('filtre les types par recherche et signale l’absence de résultat', async () => {
    await mountModal()
    const search = $<HTMLInputElement>('input[type="search"]')
    search.value = 'calend'
    search.dispatchEvent(new Event('input'))
    await wrapper!.vm.$nextTick()
    expect(document.body.querySelectorAll('[role="radiogroup"] label')).toHaveLength(1)
    search.value = 'zzz'
    search.dispatchEvent(new Event('input'))
    await wrapper!.vm.$nextTick()
    expect(document.body.textContent).toContain('Aucun type de vue ne correspond')
    expect($<HTMLButtonElement>('button[type="submit"]').disabled).toBe(true)
  })

  it('suit le type pour le nom tant que le nom n’a pas été modifié', async () => {
    await mountModal()
    const radio = $<HTMLInputElement>('input[value="table"]')
    radio.checked = true
    radio.dispatchEvent(new Event('change'))
    await wrapper!.vm.$nextTick()
    expect($<HTMLInputElement>('input[maxlength="80"]').value).toBe('Tableau')
    const name = $<HTMLInputElement>('input[maxlength="80"]')
    name.value = 'Mes achats'
    name.dispatchEvent(new Event('input'))
    const cards = $<HTMLInputElement>('input[value="cards"]')
    cards.checked = true
    cards.dispatchEvent(new Event('change'))
    await wrapper!.vm.$nextTick()
    expect($<HTMLInputElement>('input[maxlength="80"]').value).toBe('Mes achats')
  })

  it('crée la vue avec son nom, son type et l’option d’épinglage', async () => {
    await mountModal()
    const radio = $<HTMLInputElement>('input[value="calendar"]')
    radio.checked = true
    radio.dispatchEvent(new Event('change'))
    const pin = $<HTMLInputElement>('input[type="checkbox"]')
    pin.checked = false
    pin.dispatchEvent(new Event('change'))
    const name = $<HTMLInputElement>('input[maxlength="80"]')
    name.value = '  Échéances '
    name.dispatchEvent(new Event('input'))
    await wrapper!.vm.$nextTick()
    $('form').dispatchEvent(new Event('submit', { cancelable: true }))
    await wrapper!.vm.$nextTick()
    expect(wrapper!.emitted('create')).toEqual([['Échéances', 'calendar', false]])
  })

  it('désactive l’ajout pendant l’enregistrement et sans nom', async () => {
    await mountModal()
    const name = $<HTMLInputElement>('input[maxlength="80"]')
    name.value = ' '
    name.dispatchEvent(new Event('input'))
    await wrapper!.vm.$nextTick()
    expect($<HTMLButtonElement>('button[type="submit"]').disabled).toBe(true)
    await wrapper!.setProps({ busy: true })
    expect(document.body.textContent).toContain('Ajout…')
  })

  it('réinitialise le formulaire à chaque ouverture', async () => {
    await mountModal()
    const name = $<HTMLInputElement>('input[maxlength="80"]')
    name.value = 'Brouillon'
    name.dispatchEvent(new Event('input'))
    await wrapper!.setProps({ open: false })
    await wrapper!.setProps({ open: true })
    expect($<HTMLInputElement>('input[maxlength="80"]').value).toBe('Liste')
  })
})
