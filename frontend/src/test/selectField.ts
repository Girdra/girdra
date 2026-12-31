import type { VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'
import SelectField from '@/components/ds/SelectField.vue'

export function fieldBy(wrapper: VueWrapper, name: string) {
  const field = wrapper
    .findAllComponents(SelectField)
    .find((entry) => entry.props('id') === name || entry.props('ariaLabel') === name)
  if (!field) throw new Error(`Liste déroulante introuvable : ${name}`)
  return field
}

export async function chooseField(wrapper: VueWrapper, name: string, value: string) {
  fieldBy(wrapper, name).vm.$emit('update:modelValue', value)
  await nextTick()
}

export function fieldOptions(
  wrapper: VueWrapper,
  name: string,
): Array<{ value: string; label: string; disabled?: boolean }> {
  return fieldBy(wrapper, name).props('options') as Array<{
    value: string
    label: string
    disabled?: boolean
  }>
}
