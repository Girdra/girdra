import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { Select } from '@/components/ui/select'
import SelectField from './SelectField.vue'

const options = [
  { value: '', label: 'Tous' },
  { value: 'open', label: 'Ouverte' },
]

describe('SelectField', () => {
  it('affiche l’option choisie, y compris la valeur vide, sans contrôle natif', () => {
    const wrapper = mount(SelectField, {
      props: { modelValue: '', options, ariaLabel: 'État' },
    })
    expect(wrapper.find('select').exists()).toBe(false)
    expect(wrapper.get('button[aria-label="État"]').text()).toContain('Tous')
    wrapper.unmount()
  })

  it('rend la chaîne vide pour l’option « tous » et ignore une valeur inchangée', async () => {
    const wrapper = mount(SelectField, {
      props: { modelValue: 'open', options, ariaLabel: 'État' },
    })
    expect(wrapper.get('button[aria-label="État"]').text()).toContain('Ouverte')
    const root = wrapper.getComponent(Select)
    root.vm.$emit('update:modelValue', '__vide__')
    root.vm.$emit('update:modelValue', 'open')
    expect(wrapper.emitted('update:modelValue')).toEqual([['']])
    wrapper.unmount()
  })

  it('montre le texte d’attente quand la valeur ne correspond à aucune option', () => {
    const wrapper = mount(SelectField, {
      props: { modelValue: '', options: options.slice(1), placeholder: 'Choisir un statut' },
    })
    expect(wrapper.text()).toContain('Choisir un statut')
    wrapper.unmount()
  })
})
