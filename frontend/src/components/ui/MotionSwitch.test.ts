import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { defineComponent, h, nextTick, ref } from 'vue'
import Collapse from './Collapse.vue'
import MotionSwitch from './MotionSwitch.vue'

describe('MotionSwitch', () => {
  it('replaces the content at once, without waiting for an exit animation', async () => {
    const page = ref('a')
    const Host = defineComponent({
      setup: () => () => h(MotionSwitch, null, () => h('div', { key: page.value }, page.value)),
    })
    const wrapper = mount(Host)
    expect(wrapper.text()).toBe('a')
    page.value = 'b'
    await nextTick()
    await Promise.resolve()
    await nextTick()
    expect(wrapper.text()).toBe('b')
    expect(wrapper.findAll('div')).toHaveLength(1)
  })
})

describe('Collapse', () => {
  it('mounts and unmounts its content without blocking when nothing can animate', async () => {
    const open = ref(true)
    const Host = defineComponent({
      setup: () => () => h(Collapse, null, () => (open.value ? h('p', 'contenu') : undefined)),
    })
    const wrapper = mount(Host)
    expect(wrapper.text()).toBe('contenu')
    open.value = false
    await nextTick()
    expect(wrapper.text()).toBe('')
    open.value = true
    await nextTick()
    expect(wrapper.text()).toBe('contenu')
  })
})
