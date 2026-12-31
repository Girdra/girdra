import { h, type Component, type FunctionalComponent } from 'vue'
import { Translation } from 'vue-i18n'
import { i18n, type MessageKey } from '@/i18n'

/**
 * A message that contains elements, such as a link: each `{name}` of the message is a slot. The sentence
 * stays whole in the language file, so that a translation can move the element.
 */
export const MessageText: FunctionalComponent<{ message: MessageKey }> = (props, { slots }) =>
  h(Translation as Component, { keypath: props.message, scope: 'global', i18n: i18n.global }, slots)
MessageText.props = ['message']
