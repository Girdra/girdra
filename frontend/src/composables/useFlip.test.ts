import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, ref } from 'vue'
import { useFlip } from './useFlip'

const ids = ref(['a', 'b'])
const animate = vi.fn()
const mounted: Array<{ unmount: () => void }> = []
const show = () => {
  const wrapper = mount(Harness, { attachTo: document.body })
  mounted.push(wrapper)
  return wrapper
}

type Call = [Array<Record<string, string | number>>, KeyframeAnimationOptions]

const Harness = defineComponent({
  setup() {
    const root = ref<HTMLElement | null>(null)
    useFlip(root)
    return () =>
      h(
        'ul',
        { ref: root },
        ids.value.map((id) => h('li', { key: id, 'data-dnd-id': id }, id)),
      )
  },
})

describe('useFlip', () => {
  beforeEach(() => {
    ids.value = ['a', 'b']
    animate.mockReset()
    Object.defineProperty(HTMLElement.prototype, 'animate', {
      configurable: true,
      writable: true,
      value: animate,
    })
    // There is no layout in jsdom: each element is stacked, 50 px per rank.
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (
      this: HTMLElement,
    ) {
      const rank = [...(this.parentElement?.children ?? [])].indexOf(this)
      return { top: rank * 50, left: 0, width: 100, height: 40 } as DOMRect
    })
  })
  afterEach(() => {
    mounted.splice(0).forEach((wrapper) => wrapper.unmount())
    Reflect.deleteProperty(HTMLElement.prototype, 'animate')
  })

  it('moves nothing on the first render', () => {
    show()
    expect(animate).not.toHaveBeenCalled()
  })

  it('slides the elements that change place from their previous position', async () => {
    show()
    ids.value = ['b', 'a']
    await nextTick()
    const calls = animate.mock.calls as Call[]
    expect(calls).toHaveLength(2)
    const starts = calls.map(([frames]) => frames[0]!.transform).sort()
    expect(starts).toEqual(['translate(0px, -50px)', 'translate(0px, 50px)'])
    expect(calls[0]![0][1]).toEqual({ transform: 'none' })
  })

  it('fades in an item added to a view that already has some', async () => {
    show()
    ids.value = ['a', 'b', 'c']
    await nextTick()
    expect(animate).toHaveBeenCalledTimes(1)
    const [frames] = animate.mock.calls[0] as Call
    expect(frames.map((frame) => frame.opacity)).toEqual([0, 1])
  })

  it('does not animate the elements that do not move', async () => {
    show()
    ids.value = ['a', 'b']
    await nextTick()
    expect(animate).not.toHaveBeenCalled()
  })

  it('stays still when the user reduces animations', async () => {
    vi.spyOn(window, 'matchMedia').mockImplementation(
      () => ({ matches: true }) as unknown as MediaQueryList,
    )
    show()
    ids.value = ['b', 'a', 'c']
    await nextTick()
    expect(animate).not.toHaveBeenCalled()
  })
})
