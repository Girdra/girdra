import { mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { afterEach, describe, expect, it } from 'vitest'
import { useResizablePanel } from './useResizablePanel'

afterEach(() => localStorage.clear())

function mountResize() {
  let resize!: ReturnType<typeof useResizablePanel>
  const wrapper = mount(
    defineComponent({
      setup() {
        resize = useResizablePanel(() => 'test:panel-width')
        return () => null
      },
    }),
  )
  return { resize, wrapper }
}

describe('width of the panel', () => {
  it('resizes with the keyboard within the limits and restores the preference', () => {
    const { resize, wrapper } = mountResize()
    resize.keydown(new KeyboardEvent('keydown', { key: 'Home', cancelable: true }))
    expect(resize.width.value).toBe(resize.min.value)
    resize.keydown(new KeyboardEvent('keydown', { key: 'ArrowLeft', cancelable: true }))
    const width = resize.width.value
    expect(localStorage.getItem('test:panel-width')).toBe(String(width))
    wrapper.unmount()
    const reopened = mountResize()
    expect(reopened.resize.width.value).toBe(width)
    reopened.resize.keydown(new KeyboardEvent('keydown', { key: 'End', cancelable: true }))
    expect(reopened.resize.width.value).toBe(reopened.resize.max.value)
    reopened.wrapper.unmount()
  })
})
