import { DOMWrapper, mount } from '@vue/test-utils'
import { chooseField } from '@/test/selectField'
import { describe, expect, it } from 'vitest'
import FieldDialog from './FieldDialog.vue'

const body = () => new DOMWrapper(document.body)

describe('FieldDialog', () => {
  it('crée un champ texte avec son nom', async () => {
    const wrapper = mount(FieldDialog, { props: { open: true }, attachTo: document.body })
    await body().get('input[maxlength="60"]').setValue('  Fournisseur ')
    await body().get('form').trigger('submit')
    expect(wrapper.emitted('submit')![0]).toEqual([{ name: 'Fournisseur', type: 'text' }])
    wrapper.unmount()
  })

  it('exige au moins un choix pour un champ à choix et nettoie la liste', async () => {
    const wrapper = mount(FieldDialog, { props: { open: true }, attachTo: document.body })
    await body().get('input[maxlength="60"]').setValue('Priorité')
    await chooseField(wrapper, 'field-type', 'select')
    expect(body().get('[role="alert"]').text()).toContain('au moins un choix')
    await body().get('form').trigger('submit')
    expect(wrapper.emitted('submit')).toBeUndefined()
    await body().get('textarea').setValue('Basse, Haute\nHaute ;  Urgente')
    await body().get('form').trigger('submit')
    expect(wrapper.emitted('submit')![0]).toEqual([
      { name: 'Priorité', type: 'select', options: ['Basse', 'Haute', 'Urgente'] },
    ])
    wrapper.unmount()
  })

  it('affiche l’erreur du serveur', () => {
    const wrapper = mount(FieldDialog, {
      props: { open: true, error: 'Ce champ existe déjà.' },
      attachTo: document.body,
    })
    expect(body().text()).toContain('Ce champ existe déjà.')
    wrapper.unmount()
  })
})
