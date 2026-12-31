import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick } from 'vue'
import { useSortable, type SortableDrop } from './useSortable'

const zones: Record<string, string[]> = { todo: ['a', 'b', 'c'], doing: ['d'], done: [] }
const onDrop = vi.fn<(drop: SortableDrop) => void>()
let sortable: ReturnType<typeof useSortable>

const Harness = defineComponent({
  props: {
    locked: { type: Array as () => string[], default: () => [] },
    bulkIds: { type: Array as () => string[], default: () => [] },
    nest: { type: Boolean, default: false },
    nestOnly: { type: Boolean, default: false },
    outdentTo: { type: String as () => string | null, default: null },
  },
  setup(props) {
    sortable = useSortable({
      zones: () => Object.keys(zones),
      count: (zone) => zones[zone]!.length,
      canDrag: (id) => !props.locked.includes(id),
      nestable: (_id: string, targetId: string) => props.nest && targetId !== 'c',
      nestOnly: () => props.nestOnly,
      outdent: () => props.outdentTo,
      dragIds: (id) => (props.bulkIds.includes(id) ? props.bulkIds : [id]),
      onDrop: (drop) => onDrop(drop),
      label: (id) => `Card ${id}`,
      zoneLabel: (zone) => `column ${zone}`,
    })
    return () =>
      h(
        'div',
        Object.entries(zones).map(([zone, ids]) =>
          h(
            'ul',
            { ...sortable.zoneProps(zone), 'data-testid': `zone-${zone}` },
            ids.map((id) =>
              h('li', { key: id, ...sortable.itemProps(id, zone) }, [
                id,
                h('button', { type: 'button', 'data-testid': `button-${id}` }, 'Action'),
              ]),
            ),
          ),
        ),
      )
  },
})

let wrapper: ReturnType<typeof mount<typeof Harness>>
const item = (id: string) => document.body.querySelector<HTMLElement>(`[data-dnd-id="${id}"]`)!
const press = async (id: string, key: string) => {
  item(id).dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
  await nextTick()
}

function pointer(
  target: Element | Document,
  type: string,
  init: { x: number; y: number; pointerType?: string; button?: number },
) {
  const event = new MouseEvent(type, {
    clientX: init.x,
    clientY: init.y,
    button: init.button ?? 0,
    bubbles: true,
    cancelable: true,
  })
  Object.defineProperty(event, 'pointerType', { value: init.pointerType ?? 'mouse' })
  target.dispatchEvent(event)
}

const nextFrame = () => new Promise<void>((resolve) => requestAnimationFrame(() => resolve()))

/** jsdom has no layout: every item is 40px tall and stacked in its zone. */
function layout() {
  for (const [zone, ids] of Object.entries(zones)) {
    ids.forEach((id, index) => {
      item(id).getBoundingClientRect = () =>
        ({
          top: index * 50,
          height: 40,
          bottom: index * 50 + 40,
          left: 0,
          right: 100,
          width: 100,
        }) as DOMRect
    })
    void zone
  }
}

describe('useSortable', () => {
  beforeEach(() => {
    onDrop.mockReset()
    wrapper = mount(Harness, { attachTo: document.body })
    layout()
  })
  afterEach(() => {
    wrapper.unmount()
    document.body.innerHTML = ''
    vi.useRealTimers()
  })

  describe('clavier', () => {
    it('grabs a card with Space and announces how to move it', async () => {
      await press('b', ' ')
      expect(sortable.grabbed.value).toMatchObject({
        id: 'b',
        from: 'todo',
        zone: 'todo',
        index: 1,
      })
      expect(sortable.announcement.value).toContain('Card b picked up, position 2 in column todo')
      expect(sortable.announcement.value).toContain('Escape to cancel')
    })

    it('lifts the grabbed card and tilts it to the side of the last horizontal arrow', async () => {
      await press('c', ' ')
      expect(item('c').dataset.dndGrabbed).toBe('keyboard')
      expect(item('c').style.getPropertyValue('--dnd-tilt')).toBe('')
      await press('c', 'ArrowRight')
      expect(item('c').style.getPropertyValue('--dnd-tilt')).toBe('2.5deg')
      await press('c', 'ArrowLeft')
      expect(item('c').style.getPropertyValue('--dnd-tilt')).toBe('-2.5deg')
      await press('c', 'Escape')
      expect(item('c').dataset.dndGrabbed).toBeUndefined()
    })

    it('marks the column aimed at so that it lights up', async () => {
      const zone = (name: string) => document.body.querySelector(`[data-testid="zone-${name}"]`)!
      await press('c', ' ')
      expect(zone('todo').getAttribute('data-dnd-over')).toBe('true')
      await press('c', 'ArrowRight')
      expect(zone('todo').hasAttribute('data-dnd-over')).toBe(false)
      expect(zone('doing').getAttribute('data-dnd-over')).toBe('true')
    })

    it('moves down and up in the column then drops', async () => {
      await press('a', 'Enter')
      await press('a', 'ArrowDown')
      await press('a', 'ArrowDown')
      expect(sortable.grabbed.value?.index).toBe(2)
      await press('a', 'ArrowDown')
      expect(sortable.grabbed.value?.index).toBe(2)
      await press('a', 'ArrowUp')
      await press('a', ' ')
      expect(onDrop).toHaveBeenCalledWith({ id: 'a', from: 'todo', to: 'todo', index: 1 })
      expect(sortable.grabbed.value).toBeNull()
    })

    it('moves the selection together with the keyboard', async () => {
      await wrapper.setProps({ bulkIds: ['a', 'b'] })
      await press('a', ' ')
      await press('a', 'ArrowRight')
      await press('a', ' ')
      expect(onDrop).toHaveBeenCalledWith({
        id: 'a',
        ids: ['a', 'b'],
        from: 'todo',
        to: 'doing',
        index: 0,
      })
    })

    it('does not go above the first position', async () => {
      await press('b', ' ')
      await press('b', 'ArrowUp')
      await press('b', 'ArrowUp')
      expect(sortable.grabbed.value?.index).toBe(0)
    })

    it('goes to the next column with the left and right arrows', async () => {
      await press('c', ' ')
      await press('c', 'ArrowRight')
      expect(sortable.grabbed.value).toMatchObject({ zone: 'doing', index: 1 })
      await press('c', 'ArrowRight')
      expect(sortable.grabbed.value).toMatchObject({ zone: 'done', index: 0 })
      await press('c', 'ArrowRight')
      expect(sortable.grabbed.value?.zone).toBe('done')
      await press('c', 'ArrowLeft')
      expect(sortable.grabbed.value?.zone).toBe('doing')
      await press('c', ' ')
      expect(onDrop).toHaveBeenCalledWith({ id: 'c', from: 'todo', to: 'doing', index: 0 })
    })

    it('cancels with Escape without dropping anything', async () => {
      await press('a', ' ')
      await press('a', 'ArrowDown')
      await press('a', 'Escape')
      expect(sortable.grabbed.value).toBeNull()
      expect(onDrop).not.toHaveBeenCalled()
      expect(sortable.announcement.value).toContain('canceled')
    })

    it('ignores the keys that come from a control inside the card', async () => {
      const button = document.body.querySelector<HTMLElement>('[data-testid="button-a"]')!
      button.dispatchEvent(
        new KeyboardEvent('keydown', { key: ' ', bubbles: true, cancelable: true }),
      )
      expect(sortable.grabbed.value).toBeNull()
    })

    it('does not grab a locked card', async () => {
      await wrapper.setProps({ locked: ['a'] })
      await press('a', ' ')
      expect(sortable.grabbed.value).toBeNull()
      expect(item('a').getAttribute('tabindex')).toBeNull()
    })

    it('exposes the drop indicator at the position aimed at', async () => {
      await press('a', ' ')
      await press('a', 'ArrowDown')
      expect(sortable.indicatorAt('todo', 1)).toBe(true)
      expect(sortable.indicatorAt('todo', 0)).toBe(false)
      expect(sortable.indicatorAt('doing', 1)).toBe(false)
    })
  })

  describe('mouse', () => {
    const stubTarget = (zone: string | null) => {
      document.elementFromPoint = vi.fn(() =>
        zone
          ? document.body.querySelector<HTMLElement>(
              `[data-testid="zone-${zone}"] li, [data-testid="zone-${zone}"]`,
            )
          : null,
      )
    }

    it('starts dragging only after a movement threshold', () => {
      stubTarget('todo')
      pointer(item('a'), 'pointerdown', { x: 10, y: 10 })
      pointer(document, 'pointermove', { x: 12, y: 11 })
      expect(sortable.grabbed.value).toBeNull()
      pointer(document, 'pointermove', { x: 40, y: 60 })
      expect(sortable.grabbed.value).toMatchObject({ id: 'a', pointer: true })
      pointer(document, 'pointerup', { x: 40, y: 60 })
    })

    it('drops in another column at the computed position and removes the preview', async () => {
      stubTarget('todo')
      pointer(item('d'), 'pointerdown', { x: 10, y: 10 })
      pointer(document, 'pointermove', { x: 30, y: 30 })
      expect(document.body.querySelectorAll('li[style*="position: fixed"]')).toHaveLength(1)
      // pointer below the middle of the first two cards of "todo" (20 and 70) but above the third (120)
      pointer(document, 'pointermove', { x: 30, y: 100 })
      await nextFrame()
      expect(sortable.grabbed.value).toMatchObject({ zone: 'todo', index: 2 })
      pointer(document, 'pointerup', { x: 30, y: 100 })
      await nextTick()
      expect(onDrop).toHaveBeenCalledWith({ id: 'd', from: 'doing', to: 'todo', index: 2 })
      expect(document.body.querySelectorAll('li[style*="position: fixed"]')).toHaveLength(0)
      expect(item('d').style.opacity).toBe('')
      expect(sortable.grabbed.value).toBeNull()
    })

    describe('parent/child link', () => {
      it('announces the row aimed at while dragging (aria-live)', async () => {
        await wrapper.setProps({ nest: true })
        layout()
        document.elementFromPoint = vi.fn(() => item('b'))
        pointer(item('d'), 'pointerdown', { x: 10, y: 10 })
        pointer(document, 'pointermove', { x: 30, y: 30 })
        pointer(document, 'pointermove', { x: 30, y: 70 })
        await nextFrame()
        await nextTick()
        expect(sortable.announcement.value).toBe('Card d will become a sub-item of Card b.')
        pointer(document, 'pointerup', { x: 30, y: 70 })
        await nextTick()
      })

      describe('in the mode without positions (tree)', () => {
        beforeEach(async () => {
          await wrapper.setProps({ nest: true, nestOnly: true })
          layout()
        })

        it('makes the whole row a “child” zone, even near the edge', async () => {
          document.elementFromPoint = vi.fn(() => item('b'))
          pointer(item('d'), 'pointerdown', { x: 10, y: 10 })
          pointer(document, 'pointermove', { x: 30, y: 30 })
          pointer(document, 'pointermove', { x: 30, y: 52 })
          await nextFrame()
          expect(sortable.grabbed.value).toMatchObject({ intent: 'child', target: 'b' })
          expect(sortable.indicatorAt('todo', 1)).toBe(false)
          pointer(document, 'pointerup', { x: 30, y: 52 })
          await nextTick()
          expect(onDrop).toHaveBeenCalledWith(expect.objectContaining({ id: 'd', parentId: 'b' }))
        })

        it('does not apply a drop that does not change the parent', async () => {
          document.elementFromPoint = vi.fn(() => item('c'))
          pointer(item('d'), 'pointerdown', { x: 10, y: 10 })
          pointer(document, 'pointermove', { x: 30, y: 30 })
          pointer(document, 'pointermove', { x: 30, y: 120 })
          await nextFrame()
          pointer(document, 'pointerup', { x: 30, y: 120 })
          await nextTick()
          expect(onDrop).not.toHaveBeenCalled()
          expect(sortable.announcement.value).toContain('nothing changed')
        })
      })
    })

    describe('parent/child link: zones and positions', () => {
      const over = (id: string) => {
        document.elementFromPoint = vi.fn(() => item(id))
      }
      const dropOn = async (target: string, y: number) => {
        over(target)
        pointer(item('d'), 'pointerdown', { x: 10, y: 10 })
        pointer(document, 'pointermove', { x: 30, y: 30 })
        pointer(document, 'pointermove', { x: 30, y })
        await nextFrame()
        const state = sortable.grabbed.value
        pointer(document, 'pointerup', { x: 30, y })
        await nextTick()
        return state
      }

      it('turns a drop in the middle of the row into a child, without a position', async () => {
        await wrapper.setProps({ nest: true })
        layout()
        const state = await dropOn('b', 70)
        expect(state).toMatchObject({ intent: 'child', target: 'b' })
        expect(onDrop).toHaveBeenCalledWith({
          id: 'd',
          from: 'doing',
          to: 'todo',
          index: 1,
          parentId: 'b',
        })
      })

      it('creates no link near the bottom of the row: plain repositioning', async () => {
        await wrapper.setProps({ nest: true })
        layout()
        // row “b”: 50 to 90; 84 is in the bottom 30%
        const state = await dropOn('b', 84)
        expect(state).toMatchObject({ intent: 'after' })
        expect(state?.target).toBeUndefined()
        expect(onDrop).toHaveBeenCalledWith({ id: 'd', from: 'doing', to: 'todo', index: 2 })
      })

      it('never offers the link on a refused row or without the nestable option', async () => {
        await wrapper.setProps({ nest: true })
        layout()
        expect((await dropOn('c', 120))?.target).toBeUndefined()
        expect(onDrop.mock.calls[0]?.[0]).not.toHaveProperty('parentId')
        onDrop.mockReset()
        await wrapper.setProps({ nest: false })
        layout()
        expect((await dropOn('b', 70))?.target).toBeUndefined()
        expect(onDrop.mock.calls[0]?.[0]).not.toHaveProperty('parentId')
      })

      it('removes the position indicator while a row is the target of the link', async () => {
        await wrapper.setProps({ nest: true })
        layout()
        over('b')
        pointer(item('d'), 'pointerdown', { x: 10, y: 10 })
        pointer(document, 'pointermove', { x: 30, y: 30 })
        pointer(document, 'pointermove', { x: 30, y: 70 })
        await nextFrame()
        expect(sortable.isChildTarget('b')).toBe(true)
        expect(sortable.indicatorAt('todo', 1)).toBe(false)
        pointer(document, 'pointermove', { x: 30, y: 84 })
        await nextFrame()
        expect(sortable.isChildTarget('b')).toBe(false)
        expect(sortable.indicatorAt('todo', 2)).toBe(true)
        pointer(document, 'pointerup', { x: 30, y: 84 })
        await nextTick()
      })
    })

    it('moves the whole grabbed selection with the mouse', async () => {
      const selectedIds = ['a', 'b']
      await wrapper.setProps({ bulkIds: selectedIds })
      stubTarget('todo')
      pointer(item('a'), 'pointerdown', { x: 10, y: 10 })
      pointer(document, 'pointermove', { x: 30, y: 30 })
      await nextFrame()
      const preview = document.body.querySelector<HTMLElement>('li[style*="position: fixed"]')!
      expect(preview.textContent).toContain('2 items')
      expect(item('b').style.opacity).toBe('0.4')
      pointer(document, 'pointerup', { x: 30, y: 80 })
      await nextTick()
      expect(onDrop).toHaveBeenCalledWith(expect.objectContaining({ id: 'a', ids: selectedIds }))
    })

    it('keeps the preview under the grabbed point instead of centering it on the pointer', async () => {
      stubTarget('todo')
      pointer(item('b'), 'pointerdown', { x: 10, y: 60 })
      pointer(document, 'pointermove', { x: 30, y: 70 })
      const preview = document.body.querySelector<HTMLElement>('li[style*="position: fixed"]')!
      // “b” is at (0, 50): the grabbed point is at (30, 20) in the card.
      expect(preview.style.left).toBe('0px')
      expect(preview.style.top).toBe('50px')
      pointer(document, 'pointermove', { x: 130, y: 90 })
      await nextFrame()
      expect(preview.style.left).toBe('100px')
      expect(preview.style.top).toBe('70px')
      pointer(document, 'pointerup', { x: 130, y: 90 })
    })

    it('drops at the top when the pointer is above all the cards', async () => {
      stubTarget('todo')
      pointer(item('d'), 'pointerdown', { x: 10, y: 10 })
      pointer(document, 'pointermove', { x: 30, y: 30 })
      pointer(document, 'pointermove', { x: 30, y: 2 })
      pointer(document, 'pointerup', { x: 30, y: 2 })
      await nextTick()
      expect(onDrop).toHaveBeenCalledWith({ id: 'd', from: 'doing', to: 'todo', index: 0 })
    })

    it('drops nothing outside a column', async () => {
      stubTarget(null)
      pointer(item('a'), 'pointerdown', { x: 10, y: 10 })
      pointer(document, 'pointermove', { x: 30, y: 30 })
      pointer(document, 'pointerup', { x: 30, y: 30 })
      await nextTick()
      expect(onDrop).not.toHaveBeenCalled()
      expect(sortable.announcement.value).toContain('nothing changed')
    })

    it('swallows the click that follows a drag so that the card does not open', async () => {
      stubTarget('todo')
      const click = vi.fn()
      item('a').addEventListener('click', click)
      pointer(item('a'), 'pointerdown', { x: 10, y: 10 })
      pointer(document, 'pointermove', { x: 30, y: 30 })
      pointer(document, 'pointerup', { x: 30, y: 30 })
      await nextTick()
      item('a').dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }))
      expect(click).not.toHaveBeenCalled()
    })

    it('lets a plain click without a drag go through', () => {
      stubTarget('todo')
      const click = vi.fn()
      item('a').addEventListener('click', click)
      pointer(item('a'), 'pointerdown', { x: 10, y: 10 })
      pointer(document, 'pointerup', { x: 10, y: 10 })
      item('a').dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }))
      expect(click).toHaveBeenCalledTimes(1)
    })

    it('ignores a button or a control inside the card, and the right button', () => {
      stubTarget('todo')
      pointer(document.body.querySelector('[data-testid="button-a"]')!, 'pointerdown', {
        x: 10,
        y: 10,
      })
      pointer(document, 'pointermove', { x: 60, y: 60 })
      expect(sortable.grabbed.value).toBeNull()
      pointer(item('a'), 'pointerdown', { x: 10, y: 10, button: 2 })
      pointer(document, 'pointermove', { x: 60, y: 60 })
      expect(sortable.grabbed.value).toBeNull()
    })

    it('does not grab a locked card', async () => {
      stubTarget('todo')
      await wrapper.setProps({ locked: ['a'] })
      pointer(item('a'), 'pointerdown', { x: 10, y: 10 })
      pointer(document, 'pointermove', { x: 60, y: 60 })
      expect(sortable.grabbed.value).toBeNull()
    })
  })

  describe('automatic scrolling', () => {
    it('scrolls the board while the pointer stays near the edge, then computes the target again', () => {
      const frames: FrameRequestCallback[] = []
      vi.stubGlobal('requestAnimationFrame', (callback: FrameRequestCallback) =>
        frames.push(callback),
      )
      vi.stubGlobal('cancelAnimationFrame', () => undefined)
      const board = wrapper.element as HTMLElement
      board.style.overflowX = 'auto'
      Object.defineProperty(board, 'scrollWidth', { value: 900, configurable: true })
      Object.defineProperty(board, 'clientWidth', { value: 400, configurable: true })
      board.getBoundingClientRect = () => ({ left: 0, right: 400, top: 0, bottom: 300 }) as DOMRect
      document.elementFromPoint = vi.fn(() =>
        document.body.querySelector<HTMLElement>('[data-testid="zone-doing"]'),
      )
      const list = item('a').parentElement as HTMLElement
      list.parentElement!.style.overflowX = 'auto'

      pointer(item('a'), 'pointerdown', { x: 10, y: 10 })
      pointer(document, 'pointermove', { x: 30, y: 30 })
      pointer(document, 'pointermove', { x: 395, y: 30 })
      frames.shift()!(0)
      frames.shift()!(0)
      frames.shift()!(0)
      expect(board.scrollLeft).toBeGreaterThan(0)
      expect(document.elementFromPoint).toHaveBeenCalled()
      expect(sortable.grabbed.value?.zone).toBe('doing')

      const after = board.scrollLeft
      pointer(document, 'pointermove', { x: 200, y: 30 })
      frames.shift()!(0)
      frames.shift()!(0)
      expect(board.scrollLeft).toBe(after)
      pointer(document, 'pointerup', { x: 200, y: 30 })
      vi.unstubAllGlobals()
    })
  })

  describe('keyboard: parent/child link', () => {
    it('Shift+→ prepares the link with the previous row, Space confirms it', async () => {
      await wrapper.setProps({ nest: true })
      await press('b', ' ')
      expect(sortable.announcement.value).toContain('Shift+Right')
      item('b').dispatchEvent(
        new KeyboardEvent('keydown', { key: 'ArrowRight', shiftKey: true, bubbles: true }),
      )
      await nextTick()
      expect(sortable.grabbed.value).toMatchObject({ intent: 'child', target: 'a' })
      expect(sortable.isChildTarget('a')).toBe(true)
      expect(sortable.indicatorAt('todo', 1)).toBe(false)
      expect(sortable.announcement.value).toBe(
        'Card b will become a sub-item of Card a. Space to confirm, Escape to cancel.',
      )
      await press('b', ' ')
      expect(onDrop).toHaveBeenCalledWith(expect.objectContaining({ id: 'b', parentId: 'a' }))
      expect(sortable.announcement.value).toBe('Card b is now a sub-item of Card a.')
    })

    const shiftPress = async (id: string, key: string) => {
      item(id).dispatchEvent(
        new KeyboardEvent('keydown', { key, shiftKey: true, bubbles: true, cancelable: true }),
      )
      await nextTick()
    }

    it('a plain arrow cancels the prepared link', async () => {
      await wrapper.setProps({ nest: true })
      await press('b', ' ')
      await shiftPress('b', 'ArrowRight')
      await press('b', 'ArrowDown')
      expect(sortable.grabbed.value?.target).toBeUndefined()
      expect(sortable.indicatorAt('todo', 2)).toBe(true)
    })

    it('refuses without a previous row or when the row does not accept the link', async () => {
      await wrapper.setProps({ nest: true })
      await press('a', ' ')
      await shiftPress('a', 'ArrowRight')
      expect(sortable.grabbed.value?.target).toBeUndefined()
      expect(sortable.announcement.value).toContain('has no previous row')
      await press('a', 'Escape')
      // “c” refuses the link: “d” is placed right after it.
      await press('d', ' ')
      await press('d', 'ArrowLeft')
      for (let step = 0; step < 3; step++) await press('d', 'ArrowDown')
      await shiftPress('d', 'ArrowRight')
      expect(sortable.grabbed.value?.target).toBeUndefined()
      expect(sortable.announcement.value).toContain('cannot become a sub-item of')
    })

    it('Shift+← goes up one level, or to the first level', async () => {
      await wrapper.setProps({ nest: true, outdentTo: 'g' })
      await press('b', ' ')
      await shiftPress('b', 'ArrowLeft')
      expect(sortable.grabbed.value).toMatchObject({ target: 'g' })
      expect(sortable.announcement.value).toContain('will move up one level')
      await wrapper.setProps({ outdentTo: '' })
      await shiftPress('b', 'ArrowLeft')
      expect(sortable.grabbed.value).toMatchObject({ detach: true })
      expect(sortable.grabbed.value?.target).toBeUndefined()
      expect(sortable.indicatorAt('todo', 1)).toBe(false)
      await press('b', ' ')
      expect(onDrop).toHaveBeenCalledWith(expect.objectContaining({ id: 'b', parentId: '' }))
      expect(sortable.announcement.value).toBe('Card b is now at the top level.')
    })

    it('Shift+← reports an item without a parent', async () => {
      await wrapper.setProps({ nest: true, outdentTo: null })
      await press('b', ' ')
      await shiftPress('b', 'ArrowLeft')
      expect(sortable.announcement.value).toContain('has no parent to leave')
      expect(sortable.grabbed.value?.detach).toBeUndefined()
    })

    it('without grabbing first, Shift+→ and Shift+← apply the link directly', async () => {
      await wrapper.setProps({ nest: true })
      await shiftPress('b', 'ArrowRight')
      expect(onDrop).toHaveBeenCalledWith(expect.objectContaining({ id: 'b', parentId: 'a' }))
      onDrop.mockReset()
      await wrapper.setProps({ outdentTo: '' })
      await shiftPress('b', 'ArrowLeft')
      expect(onDrop).toHaveBeenCalledWith(expect.objectContaining({ id: 'b', parentId: '' }))
      expect(sortable.grabbed.value).toBeNull()
    })

    it('in the mode without positions, Space without a prepared link applies nothing', async () => {
      await wrapper.setProps({ nest: true, nestOnly: true })
      await press('b', ' ')
      await press('b', 'ArrowDown')
      await press('b', ' ')
      expect(onDrop).not.toHaveBeenCalled()
      expect(sortable.announcement.value).toContain('nothing changed')
    })
  })

  describe('tactile', () => {
    it('requires a long press before grabbing, so that scrolling still works', () => {
      vi.useFakeTimers()
      document.elementFromPoint = vi.fn(() =>
        document.body.querySelector('[data-testid="zone-todo"]'),
      )
      pointer(item('a'), 'pointerdown', { x: 10, y: 10, pointerType: 'touch' })
      vi.advanceTimersByTime(100)
      expect(sortable.grabbed.value).toBeNull()
      vi.advanceTimersByTime(300)
      expect(sortable.grabbed.value).toMatchObject({ id: 'a', pointer: true })
      pointer(document, 'pointerup', { x: 10, y: 10, pointerType: 'touch' })
    })

    it('gives up when the finger moves before the end of the long press: it is a scroll', () => {
      vi.useFakeTimers()
      pointer(item('a'), 'pointerdown', { x: 10, y: 10, pointerType: 'touch' })
      pointer(document, 'pointermove', { x: 10, y: 80, pointerType: 'touch' })
      vi.advanceTimersByTime(500)
      expect(sortable.grabbed.value).toBeNull()
    })
  })
})
