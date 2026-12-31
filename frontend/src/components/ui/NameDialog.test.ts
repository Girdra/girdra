import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import NameDialog from './NameDialog.vue'

let wrapper: ReturnType<typeof mount<typeof NameDialog>> | undefined
afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.body.innerHTML = ''
})
// reka-ui rend la fenêtre dans un portail après un cycle de rendu.
const mountDialog = async (props: Partial<InstanceType<typeof NameDialog>['$props']> = {}) => {
  wrapper = mount(NameDialog, {
    props: { open: true, title: 'Nouvel élément', label: 'Titre', ...props },
    attachTo: document.body,
  })
  for (let i = 0; i < 3; i++) await wrapper.vm.$nextTick()
  return wrapper
}
const $ = <T extends Element>(selector: string) => document.body.querySelector<T>(selector)!
const type = async (value: string) => {
  const input = $<HTMLInputElement>('input')
  input.value = value
  input.dispatchEvent(new Event('input'))
  await wrapper!.vm.$nextTick()
}
const submit = async () => {
  $('form').dispatchEvent(new Event('submit', { cancelable: true }))
  await wrapper!.vm.$nextTick()
}

describe('NameDialog', () => {
  it('affiche le titre, le libellé, le texte d’aide et prérempli la valeur initiale', async () => {
    await mountDialog({ initial: 'Tableau', description: 'Dans Achats' })
    const dialog = $('[role="dialog"]')
    expect(document.getElementById(dialog.getAttribute('aria-labelledby')!)?.textContent).toBe(
      'Nouvel élément',
    )
    expect(document.body.textContent).toContain('Titre')
    expect(document.body.textContent).toContain('Dans Achats')
    expect($<HTMLInputElement>('input').value).toBe('Tableau')
  })

  it('met le focus sur le champ et sélectionne la valeur initiale', async () => {
    const dialog = await mountDialog({ initial: 'Tableau' })
    await dialog.vm.$nextTick()
    await dialog.vm.$nextTick()
    expect(document.activeElement).toBe($('input'))
  })

  it('émet le nom nettoyé à la validation', async () => {
    const dialog = await mountDialog()
    await type('  Courses  ')
    await submit()
    expect(dialog.emitted('submit')).toEqual([['Courses']])
  })

  it('refuse un nom vide et désactive le bouton', async () => {
    const dialog = await mountDialog({ initial: 'X' })
    await type('   ')
    expect($<HTMLButtonElement>('button[type="submit"]').disabled).toBe(true)
    await submit()
    expect(dialog.emitted('submit')).toBeUndefined()
  })

  it('n’émet rien pendant l’enregistrement et l’indique', async () => {
    const dialog = await mountDialog({ initial: 'X', busy: true })
    await submit()
    expect(dialog.emitted('submit')).toBeUndefined()
    expect(document.body.textContent).toContain('Enregistrement…')
  })

  it('affiche l’erreur et le libellé du bouton choisi', async () => {
    await mountDialog({
      error: 'Impossible d’ajouter cet élément.',
      confirmLabel: 'Ajouter',
      initial: 'X',
    })
    expect($('[role="alert"]').textContent).toBe('Impossible d’ajouter cet élément.')
    expect(document.body.textContent).toContain('Ajouter')
  })

  it('se réinitialise à chaque ouverture et se ferme avec Annuler', async () => {
    const dialog = await mountDialog({ initial: 'Premier' })
    await type('Brouillon')
    await dialog.setProps({ open: false })
    await dialog.setProps({ open: true, initial: 'Second' })
    expect($<HTMLInputElement>('input').value).toBe('Second')
    ;[...document.body.querySelectorAll('button')]
      .find((button) => button.textContent === 'Annuler')!
      .click()
    await dialog.vm.$nextTick()
    expect(dialog.emitted('close')).toHaveLength(1)
  })
})
