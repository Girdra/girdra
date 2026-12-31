import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import LanguageField from './LanguageField.vue'

const english = { code: 'en', name: 'English' }

describe('LanguageField', () => {
  it('stays hidden while there is only one language', () => {
    expect(
      mount(LanguageField, { props: { languages: [english] } })
        .find('label')
        .exists(),
    ).toBe(false)
  })

  it('shows the active language when there are several', () => {
    const wrapper = mount(LanguageField, {
      props: { languages: [english, { code: 'en-x-pirate', name: 'Pirate' }] },
    })
    expect(wrapper.get('label').text()).toBe('Language')
    expect(wrapper.get('button').text()).toContain('English')
  })
})
