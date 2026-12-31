import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { dropIntent, type DropIntent } from '@/lib/dropIntent'
import { t } from '@/i18n'

export type SortableDrop = {
  id: string
  ids?: string[]
  from: string
  to: string
  index: number
  /**
   * Present when the drop changes the parent (no position): the id of the parent row, or an empty
   * string to put the item back at the first level.
   */
  parentId?: string
}
export type Grabbed = {
  id: string
  ids?: string[]
  from: string
  zone: string
  index: number
  pointer: boolean
  /** Intent of the drop on a row: before, after or child. */
  intent?: DropIntent | undefined
  /** Hovered row when `intent` is `child`. */
  target?: string | undefined
  /** With the keyboard: the item moves up to the first level (without a parent). */
  detach?: boolean | undefined
}

type Options = {
  /** Zones in reading order: keyboard left and right move an item to the neighbour zone. */
  zones: () => string[]
  /** Number of items currently in a zone. */
  count: (zone: string) => number
  canDrag?: (id: string) => boolean
  /** Enables the “child” zone at the center of the rows for which this check accepts the link. */
  nestable?: (id: string, targetId: string) => boolean
  /**
   * True when positions make no sense for this item (tree, rows grouped below their parent): the
   * whole row becomes a “child” zone, without a before/after indicator, and a drop that does not
   * change the parent is not applied.
   */
  nestOnly?: (id: string) => boolean
  /**
   * Target parent when the item moves up one level (Shift+←): the id of the grandparent, an empty
   * string for the first level, `null` if the item has no parent to leave.
   */
  outdent?: (id: string) => string | null
  dragIds?: (id: string) => string[]
  onDrop: (drop: SortableDrop) => void | Promise<void>
  label?: (id: string) => string
  zoneLabel?: (zone: string) => string
}

const MOUSE_THRESHOLD = 5
const TOUCH_HOLD_MS = 280
const TOUCH_TOLERANCE = 10
const EDGE = 56
const MAX_SCROLL_STEP = 18
/** Tilt of the copy: follows the horizontal speed, in the direction of the movement. */
const MAX_TILT = 9
const TILT_PER_PX = 0.9
const TILT_REST = 1.5
const TILT_EASE = 0.2
const LIFT_SCALE = 1.04
const SETTLE_MS = 160
const LANDED_MS = 600
const INTERACTIVE =
  'button, a, input, select, textarea, label, [contenteditable="true"], [data-no-drag]'

/**
 * Drag and drop between ordered zones, with the same moves available at the keyboard.
 *
 * - pointer: a mouse drags after a few pixels, a finger after a short hold so scrolling still works;
 * - keyboard: Space or Enter picks an item up, arrows move it (up/down inside a zone,
 *   left/right to the neighbour zone), Space or Enter drops it, Escape cancels;
 * - every step is announced through `announcement`, to render in an `aria-live` region.
 */
export function useSortable(options: Options) {
  const grabbed = ref<Grabbed | null>(null)
  const announcement = ref('')

  let preview: HTMLElement | null = null
  let source: HTMLElement | null = null
  let start: { x: number; y: number; id: string; zone: string; pointerType: string } | null = null
  let holdTimer: ReturnType<typeof setTimeout> | undefined
  let dragging = false
  const grabOffset = { x: 0, y: 0 }
  let pointer: { x: number; y: number } | null = null
  let scrollFrame: number | undefined
  let tiltFrame: number | undefined
  let pointerFrame: number | undefined
  let latestPointer: { x: number; y: number } | null = null
  let cachedZoneItems = new Map<HTMLElement, HTMLElement[]>()
  let draggedIds = new Set<string>()
  let draggedElements: HTMLElement[] = []
  let tilt = 0
  let restSide = 1
  let lastX = 0

  const draggable = (id: string) => options.canDrag?.(id) ?? true
  const name = (id: string) => options.label?.(id) ?? t('drag.item')
  const zoneName = (zone: string) => options.zoneLabel?.(zone) ?? zone

  const zoneElement = (zone: string) =>
    [...document.querySelectorAll<HTMLElement>('[data-dnd-zone]')].find(
      (element) => element.dataset.dndZone === zone,
    )

  function cacheDropZones() {
    cachedZoneItems = new Map(
      [...document.querySelectorAll<HTMLElement>('[data-dnd-zone]')].map((zone) => [
        zone,
        [...zone.querySelectorAll<HTMLElement>('[data-dnd-id]')].filter(
          (item) => !draggedIds.has(item.dataset.dndId ?? ''),
        ),
      ]),
    )
  }

  function indexAt(zoneEl: HTMLElement, y: number) {
    const items = cachedZoneItems.get(zoneEl) ?? []
    let low = 0
    let high = items.length
    while (low < high) {
      const middle = (low + high) >>> 1
      const rect = items[middle]!.getBoundingClientRect()
      if (rect.top + rect.height / 2 < y) low = middle + 1
      else high = middle
    }
    return low
  }

  function locate(x: number, y: number) {
    const element = document.elementFromPoint(x, y)
    const zoneEl = element?.closest<HTMLElement>('[data-dnd-zone]')
    if (!zoneEl?.dataset.dndZone) return null
    const place = { zone: zoneEl.dataset.dndZone, index: indexAt(zoneEl, y) }
    const row = element?.closest<HTMLElement>('[data-dnd-id]')
    const targetId = row?.dataset.dndId
    if (!options.nestable || !row || !targetId || !start || draggedIds.has(targetId))
      return { ...place, intent: undefined, target: undefined }
    const canNest = [...draggedIds].every((id) => options.nestable?.(id, targetId))
    if (options.nestOnly?.(start.id)) {
      // No position in this view: the whole row is the “child” zone.
      return canNest
        ? { ...place, intent: 'child' as const, target: targetId }
        : { ...place, intent: undefined, target: undefined }
    }
    const rect = row.getBoundingClientRect()
    const intent = dropIntent(y - rect.top, rect.height, canNest)
    return { ...place, intent, target: intent === 'child' ? targetId : undefined }
  }

  const reducedMotion = () => window.matchMedia?.('(prefers-reduced-motion: reduce)').matches

  function movePreview(x: number, y: number) {
    if (!preview) return
    preview.style.left = `${x - grabOffset.x}px`
    preview.style.top = `${y - grabOffset.y}px`
  }

  /**
   * Tilts the copy towards the side it is pulled to: the smoothed horizontal speed gives the angle,
   * and it comes back to a slight tilt (side of the last movement) when the pointer rests. The
   * rotation turns around the grabbed point, like a card held between two fingers.
   */
  function tiltStep() {
    tiltFrame = undefined
    if (!dragging || !preview || !pointer) return
    const velocity = pointer.x - lastX
    lastX = pointer.x
    if (Math.abs(velocity) > 0.5) restSide = Math.sign(velocity)
    const target =
      Math.abs(velocity) > 0.5
        ? Math.max(-MAX_TILT, Math.min(MAX_TILT, velocity * TILT_PER_PX))
        : restSide * TILT_REST
    tilt += (target - tilt) * TILT_EASE
    preview.style.rotate = `${tilt.toFixed(2)}deg`
    tiltFrame = requestAnimationFrame(tiltStep)
  }

  function beginPointerDrag(element: HTMLElement, x: number, y: number) {
    if (!start) return
    dragging = true
    source = element
    source.style.opacity = '0.4'
    document.body.style.userSelect = 'none'
    window.getSelection()?.removeAllRanges()
    preview = element.cloneNode(true) as HTMLElement
    const ids = [...new Set(options.dragIds?.(start.id) ?? [start.id])]
    if (!ids.includes(start.id)) ids.unshift(start.id)
    draggedIds = new Set(ids)
    cacheDropZones()
    draggedElements = [...document.querySelectorAll<HTMLElement>('[data-dnd-id]')].filter((item) =>
      draggedIds.has(item.dataset.dndId ?? ''),
    )
    if (!draggedElements.includes(element)) draggedElements.push(element)
    for (const draggedElement of draggedElements) draggedElement.style.opacity = '0.4'
    const rect = element.getBoundingClientRect()
    grabOffset.x = x - rect.left
    grabOffset.y = y - rect.top
    tilt = 0
    restSide = 1
    lastX = x
    Object.assign(preview.style, {
      position: 'fixed',
      width: `${rect.width}px`,
      margin: '0',
      pointerEvents: 'none',
      opacity: '0.95',
      zIndex: '60',
      transformOrigin: `${grabOffset.x}px ${grabOffset.y}px`,
      boxShadow: 'var(--shadow-lg)',
      transition: 'none',
    })
    preview.removeAttribute('id')
    preview.removeAttribute('data-dnd-id')
    preview.removeAttribute('data-dnd-grabbed')
    if (ids.length > 1) {
      const badge = document.createElement('span')
      badge.textContent = t('board.count', { count: ids.length })
      Object.assign(badge.style, {
        position: 'absolute',
        top: '-0.55rem',
        right: '-0.55rem',
        padding: '0.2rem 0.45rem',
        borderRadius: '9999px',
        background: 'var(--color-primary)',
        color: 'var(--color-primary-foreground)',
        fontSize: '0.75rem',
        fontWeight: '600',
        boxShadow: 'var(--shadow-md)',
      })
      preview.append(badge)
    }
    document.body.append(preview)
    // Lift: the copy grows a little when grabbed, then tilts with the movement.
    if (!reducedMotion()) {
      preview.style.scale = String(LIFT_SCALE)
      preview.animate?.([{ scale: 1 }, { scale: LIFT_SCALE }], {
        duration: SETTLE_MS,
        easing: 'cubic-bezier(0.34, 1.56, 0.64, 1)',
      })
    }
    grabbed.value = {
      id: start.id,
      ...(ids.length > 1 ? { ids } : {}),
      from: start.zone,
      zone: start.zone,
      index: 0,
      pointer: true,
    }
    announcement.value =
      ids.length > 1
        ? t('drag.manyPickedUp', { count: ids.length })
        : t('drag.pickedUp', { name: name(start.id) })
    movePreview(x, y)
    pointer = { x, y }
    scrollFrame = requestAnimationFrame(autoScroll)
    if (!reducedMotion()) tiltFrame = requestAnimationFrame(tiltStep)
    document.addEventListener('touchmove', blockScroll, { passive: false })
  }

  /** Nearest ancestor that scrolls sideways: a Board wider than the screen. */
  function scroller(element: HTMLElement | null): HTMLElement | null {
    for (let node = element?.parentElement; node; node = node.parentElement) {
      const overflow = getComputedStyle(node).overflowX
      if ((overflow === 'auto' || overflow === 'scroll') && node.scrollWidth > node.clientWidth)
        return node
    }
    return null
  }

  const speed = (distanceToEdge: number) =>
    Math.ceil((MAX_SCROLL_STEP * (EDGE - Math.max(0, distanceToEdge))) / EDGE)

  /** Scrolls while the pointer rests near an edge, so far columns and rows stay reachable. */
  function autoScroll() {
    scrollFrame = undefined
    if (!dragging || !pointer) return
    let moved = false
    const box = scroller(source)
    if (box) {
      const rect = box.getBoundingClientRect()
      const left = Math.max(rect.left, 0)
      const right = Math.min(rect.right, window.innerWidth)
      if (pointer.x < left + EDGE && box.scrollLeft > 0) {
        box.scrollLeft -= speed(pointer.x - left)
        moved = true
      } else if (pointer.x > right - EDGE && box.scrollLeft < box.scrollWidth - box.clientWidth) {
        box.scrollLeft += speed(right - pointer.x)
        moved = true
      }
    }
    if (pointer.y < EDGE && window.scrollY > 0) {
      window.scrollBy(0, -speed(pointer.y))
      moved = true
    } else if (pointer.y > window.innerHeight - EDGE) {
      const before = window.scrollY
      window.scrollBy(0, speed(window.innerHeight - pointer.y))
      moved ||= window.scrollY !== before
    }
    if (moved) retarget()
    scrollFrame = requestAnimationFrame(autoScroll)
  }

  /** Content moved under a resting pointer: work out the drop target again. */
  function retarget() {
    if (!pointer || !start || !grabbed.value) return
    const place = locate(pointer.x, pointer.y)
    grabbed.value = place
      ? { ...grabbed.value, ...place }
      : { ...grabbed.value, zone: '', index: 0, intent: undefined, target: undefined }
  }

  const blockScroll = (event: TouchEvent) => {
    if (dragging) event.preventDefault()
  }

  function processPointerMove() {
    pointerFrame = undefined
    if (!start || !dragging || !latestPointer) return
    const { x, y } = latestPointer
    movePreview(x, y)
    pointer = { x, y }
    const place = locate(x, y)
    if (place && grabbed.value) grabbed.value = { ...grabbed.value, ...place }
    else if (grabbed.value)
      grabbed.value = { ...grabbed.value, zone: '', index: 0, intent: undefined, target: undefined }
  }

  function onPointerMove(event: PointerEvent) {
    if (!start) return
    if (!dragging) {
      const distance = Math.hypot(event.clientX - start.x, event.clientY - start.y)
      if (start.pointerType === 'mouse' && distance > MOUSE_THRESHOLD && source) {
        beginPointerDrag(source, event.clientX, event.clientY)
      } else {
        // The finger moved before the hold ended: the user is scrolling, not dragging.
        if (start.pointerType !== 'mouse' && distance > TOUCH_TOLERANCE) cleanup()
        return
      }
    }
    latestPointer = { x: event.clientX, y: event.clientY }
    // Auto-scroll follows the last known point right away, without waiting for the target to be
    // measured.
    pointer = latestPointer
    if (pointerFrame === undefined) pointerFrame = requestAnimationFrame(processPointerMove)
  }

  function swallowNextClick() {
    const stop = (event: Event) => {
      event.stopPropagation()
      event.preventDefault()
    }
    document.addEventListener('click', stop, { capture: true, once: true })
    setTimeout(() => document.removeEventListener('click', stop, true), 0)
  }

  async function onPointerUp(event: PointerEvent) {
    if (dragging) {
      latestPointer = { x: event.clientX, y: event.clientY }
      processPointerMove()
    }
    const wasDragging = dragging
    const current = grabbed.value
    cleanup()
    if (!wasDragging || !current) return
    swallowNextClick()
    if (!current.zone) {
      announcement.value = t('drag.droppedOutside', { name: name(current.id) })
      return
    }
    await commit(current)
  }

  async function commit(current: Grabbed) {
    const parentId = current.target ?? (current.detach ? '' : undefined)
    if (parentId === undefined && options.nestOnly?.(current.id)) {
      announcement.value = t('drag.noChange', { name: name(current.id) })
      return
    }
    announcement.value = current.target
      ? t('drag.becomesSubitem', { name: name(current.id), parent: name(current.target) })
      : current.detach
        ? t('drag.becomesRoot', { name: name(current.id) })
        : current.ids?.length
          ? t('drag.manyMoved', { count: current.ids.length, zone: zoneName(current.zone) })
          : t('drag.moved', {
              name: name(current.id),
              zone: zoneName(current.zone),
              position: current.index + 1,
            })
    await options.onDrop({
      id: current.id,
      ...(current.ids ? { ids: current.ids } : {}),
      from: current.from,
      to: current.zone,
      index: current.index,
      ...(parentId !== undefined ? { parentId } : {}),
    })
    await nextTick()
    const landed = document.querySelector<HTMLElement>(`[data-dnd-id="${CSS.escape(current.id)}"]`)
    landed?.focus()
    if (landed && !reducedMotion()) {
      landed.classList.add('dnd-landed')
      setTimeout(() => landed.classList.remove('dnd-landed'), LANDED_MS)
    }
  }

  /** The copy straightens and fades instead of disappearing at once (except on unmount). */
  function settlePreview(element: HTMLElement | null, animated: boolean) {
    if (!element) return
    if (!animated || reducedMotion() || typeof element.animate !== 'function') {
      element.remove()
      return
    }
    const finish = () => element.remove()
    const animation = element.animate(
      [
        { opacity: 0.95, scale: LIFT_SCALE },
        { opacity: 0, scale: 0.96 },
      ],
      { duration: SETTLE_MS, easing: 'ease-out', fill: 'forwards' },
    )
    animation.onfinish = finish
    animation.oncancel = finish
    element.style.rotate = '0deg'
    element.style.transition = `rotate ${SETTLE_MS}ms ease-out`
  }

  function cleanup(settle = true) {
    clearTimeout(holdTimer)
    if (scrollFrame !== undefined) cancelAnimationFrame(scrollFrame)
    scrollFrame = undefined
    if (pointerFrame !== undefined) cancelAnimationFrame(pointerFrame)
    pointerFrame = undefined
    if (tiltFrame !== undefined) cancelAnimationFrame(tiltFrame)
    tiltFrame = undefined
    pointer = null
    document.removeEventListener('pointermove', onPointerMove)
    document.removeEventListener('pointerup', onPointerUp)
    document.removeEventListener('pointercancel', onPointerCancel)
    document.removeEventListener('touchmove', blockScroll)
    settlePreview(preview, settle)
    preview = null
    for (const item of draggedElements) item.style.opacity = ''
    draggedElements = []
    cachedZoneItems.clear()
    draggedIds.clear()
    latestPointer = null
    document.body.style.userSelect = ''
    source = null
    start = null
    dragging = false
    if (grabbed.value?.pointer) grabbed.value = null
  }

  function onPointerCancel() {
    cleanup()
  }

  function onPointerDown(event: PointerEvent, id: string, zone: string) {
    if (!draggable(id) || (event.pointerType === 'mouse' && event.button !== 0)) return
    const target = event.target as HTMLElement
    const control = target.closest(INTERACTIVE)
    if (control && !control.matches('[data-drag-handle]')) return
    const element = event.currentTarget as HTMLElement
    start = { x: event.clientX, y: event.clientY, id, zone, pointerType: event.pointerType }
    source = element
    document.addEventListener('pointermove', onPointerMove)
    document.addEventListener('pointerup', onPointerUp)
    document.addEventListener('pointercancel', onPointerCancel)
    if (event.pointerType !== 'mouse')
      holdTimer = setTimeout(
        () => beginPointerDrag(element, start?.x ?? 0, start?.y ?? 0),
        TOUCH_HOLD_MS,
      )
  }

  function currentIndex(id: string, zone: string) {
    const zoneEl = zoneElement(zone)
    if (!zoneEl) return 0
    const moving = new Set(options.dragIds?.(id) ?? [id])
    let index = 0
    for (const element of zoneEl.querySelectorAll<HTMLElement>('[data-dnd-id]')) {
      const itemId = element.dataset.dndId ?? ''
      if (itemId === id) return index
      if (!moving.has(itemId)) index++
    }
    return index
  }

  /** Ids of the rows of a zone, in display order, without the moved rows. */
  function rowIds(zone: string, moving: Set<string>) {
    return [...(zoneElement(zone)?.querySelectorAll<HTMLElement>('[data-dnd-id]') ?? [])]
      .map((element) => element.dataset.dndId ?? '')
      .filter((rowId) => rowId && !moving.has(rowId))
  }

  /**
   * Shift+→: the item becomes the child of the row before it; Shift+←: it moves up one level.
   * Returns the target drop state, or `null` (with an announcement) when this is not possible.
   */
  function nestStep(current: Grabbed, direction: 1 | -1): Grabbed | null {
    const ids = current.ids ?? [current.id]
    if (direction === 1) {
      const target = rowIds(current.zone, new Set(ids))[current.index - 1]
      if (!target || !ids.every((id) => options.nestable?.(id, target))) {
        announcement.value = target
          ? t('drag.cannotNest', { name: name(current.id), parent: name(target) })
          : t('drag.noPreviousRow', { name: name(current.id) })
        return null
      }
      announcement.value = t('drag.willNest', { name: name(current.id), parent: name(target) })
      return { ...current, intent: 'child', target, detach: undefined }
    }
    const parent = options.outdent?.(current.id)
    if (parent === null || parent === undefined) {
      announcement.value = t('drag.noParent', { name: name(current.id) })
      return null
    }
    announcement.value = parent
      ? t('drag.willMoveUp', { name: name(current.id), parent: name(parent) })
      : t('drag.willBecomeRoot', { name: name(current.id) })
    return parent
      ? { ...current, intent: 'child', target: parent, detach: undefined }
      : { ...current, intent: undefined, target: undefined, detach: true }
  }

  function onKeydown(event: KeyboardEvent, id: string, zone: string) {
    if (event.target !== event.currentTarget || !draggable(id)) return
    const current = grabbed.value
    const nesting =
      options.nestable !== undefined &&
      event.shiftKey &&
      (event.key === 'ArrowRight' || event.key === 'ArrowLeft')
    if ((!current || current.id !== id) && nesting) {
      // Without grabbing first: Shift+→ / Shift+← apply the link directly, like an indentation.
      event.preventDefault()
      const ids = [...new Set(options.dragIds?.(id) ?? [id])]
      const index = currentIndex(id, zone)
      const next = nestStep(
        { id, ...(ids.length > 1 ? { ids } : {}), from: zone, zone, index, pointer: false },
        event.key === 'ArrowRight' ? 1 : -1,
      )
      if (next) void commit(next)
      return
    }
    if (!current || current.id !== id) {
      if (event.key === ' ' || event.key === 'Enter') {
        event.preventDefault()
        const index = currentIndex(id, zone)
        ;(event.currentTarget as HTMLElement).style.removeProperty('--dnd-tilt')
        const ids = [...new Set(options.dragIds?.(id) ?? [id])]
        grabbed.value = {
          id,
          ...(ids.length > 1 ? { ids } : {}),
          from: zone,
          zone,
          index,
          pointer: false,
        }
        announcement.value =
          (ids.length > 1
            ? t('drag.manyGrabbed', {
                count: ids.length,
                position: index + 1,
                zone: zoneName(zone),
              })
            : t('drag.grabbed', { name: name(id), position: index + 1, zone: zoneName(zone) })) +
          ' ' +
          (options.nestable ? t('drag.keysNested') : t('drag.keys'))
      }
      return
    }
    if (event.key === 'Escape') {
      event.preventDefault()
      grabbed.value = null
      announcement.value = t('drag.cancelled', { name: name(id) })
      return
    }
    if (event.key === ' ' || event.key === 'Enter') {
      event.preventDefault()
      grabbed.value = null
      void commit(current)
      return
    }
    if (nesting) {
      event.preventDefault()
      const next = nestStep(current, event.key === 'ArrowRight' ? 1 : -1)
      if (next) grabbed.value = next
      return
    }
    const zones = options.zones()
    let { zone: nextZone, index } = current
    if (event.key === 'ArrowUp') index = Math.max(0, index - 1)
    else if (event.key === 'ArrowDown') {
      const others = options.count(nextZone) - (nextZone === current.from ? 1 : 0)
      index = Math.min(others, index + 1)
    } else if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
      const at = zones.indexOf(nextZone)
      const target = zones[at + (event.key === 'ArrowLeft' ? -1 : 1)]
      if (!target) return
      nextZone = target
      index = Math.min(index, options.count(target) - (target === current.from ? 1 : 0))
    } else return
    event.preventDefault()
    if (event.key === 'ArrowLeft' || event.key === 'ArrowRight')
      (event.currentTarget as HTMLElement).style.setProperty(
        '--dnd-tilt',
        event.key === 'ArrowLeft' ? '-2.5deg' : '2.5deg',
      )
    grabbed.value = {
      ...current,
      zone: nextZone,
      index,
      intent: undefined,
      target: undefined,
      detach: undefined,
    }
    announcement.value = t('drag.position', {
      name: name(id),
      zone: zoneName(nextZone),
      position: index + 1,
    })
  }

  /** Attributes to bind on every draggable item. */
  function itemProps(id: string, zone: string) {
    return {
      'data-dnd-id': id,
      'aria-roledescription': draggable(id) ? t('drag.draggable') : undefined,
      'data-dnd-grabbed':
        grabbed.value?.id === id ? (grabbed.value.pointer ? 'pointer' : 'keyboard') : undefined,
      tabindex: draggable(id) ? 0 : undefined,
      onPointerdown: (event: PointerEvent) => onPointerDown(event, id, zone),
      onKeydown: (event: KeyboardEvent) => onKeydown(event, id, zone),
    }
  }

  /** Attributes to bind on every drop zone. */
  const zoneProps = (zone: string) => ({
    'data-dnd-zone': zone,
    'data-dnd-over': grabbed.value?.zone === zone ? 'true' : undefined,
  })

  /** True where the drop indicator belongs: before the item at `index` of `zone`. */
  const indicatorAt = (zone: string, index: number) =>
    grabbed.value !== null &&
    grabbed.value.zone === zone &&
    grabbed.value.index === index &&
    !grabbed.value.target &&
    !grabbed.value.detach &&
    !options.nestOnly?.(grabbed.value.id)

  /** True for the row that would become the parent if the item were released now. */
  const isChildTarget = (id: string) => grabbed.value?.target === id

  // With the pointer, the announcement follows the target row: the screen reader knows where the
  // item will land.
  watch(
    () => grabbed.value?.target,
    (target) => {
      if (target && grabbed.value?.pointer)
        announcement.value = t('drag.willNestShort', {
          name: name(grabbed.value.id),
          parent: name(target),
        })
    },
  )

  onBeforeUnmount(() => cleanup(false))

  return { grabbed, announcement, itemProps, zoneProps, indicatorAt, isChildTarget }
}
