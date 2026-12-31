import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { dropIntent, type DropIntent } from '@/lib/dropIntent'

export type SortableDrop = {
  id: string
  ids?: string[]
  from: string
  to: string
  index: number
  /**
   * Présent quand le dépôt change le parent (aucune position) : l'identifiant de la ligne parente,
   * ou une chaîne vide pour remettre l'élément au premier niveau.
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
  /** Intention du dépôt sur une ligne : avant, après ou enfant. */
  intent?: DropIntent | undefined
  /** Ligne survolée quand `intent` vaut `child`. */
  target?: string | undefined
  /** Au clavier : l'élément remonte au premier niveau (sans parent). */
  detach?: boolean | undefined
}

type Options = {
  /** Zones in reading order: keyboard left and right move an item to the neighbour zone. */
  zones: () => string[]
  /** Number of items currently in a zone. */
  count: (zone: string) => number
  canDrag?: (id: string) => boolean
  /** Active la zone « enfant » au centre des lignes pour lesquelles ce contrôle accepte le lien. */
  nestable?: (id: string, targetId: string) => boolean
  /**
   * Vrai quand les positions n'ont pas de sens pour cet élément (arbre, lignes groupées sous leur
   * parent) : toute la ligne devient une zone « enfant », sans indicateur avant/après, et un
   * dépôt qui ne change pas de parent n'est pas appliqué.
   */
  nestOnly?: (id: string) => boolean
  /**
   * Parent visé quand on remonte l'élément d'un niveau (Maj+←) : l'identifiant du grand-parent,
   * une chaîne vide pour le premier niveau, `null` si l'élément n'a pas de parent à quitter.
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
/** Inclinaison du double : suit la vitesse horizontale, dans le sens du mouvement. */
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
  const name = (id: string) => options.label?.(id) ?? 'élément'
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
      // Pas de position dans cette vue : la ligne entière est la zone « enfant ».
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
   * Penche le double du côté où on le tire : la vitesse horizontale lissée donne l'angle, et il
   * revient vers une légère inclinaison (côté du dernier mouvement) quand le pointeur se repose.
   * La rotation pivote autour du point saisi, comme une carte tenue entre deux doigts.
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
      badge.textContent = `${ids.length} éléments`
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
    // Soulèvement : le double grossit un peu à la saisie, puis penche selon le mouvement.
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
        ? `${ids.length} éléments saisis. Déposez-les sur un groupe.`
        : `${name(start.id)} saisi. Déposez-le sur une colonne.`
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
    // L’auto-défilement suit immédiatement le dernier point connu, sans attendre la mesure de cible.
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
      announcement.value = `${name(current.id)} déposé hors d’une colonne : aucun changement.`
      return
    }
    await commit(current)
  }

  async function commit(current: Grabbed) {
    const parentId = current.target ?? (current.detach ? '' : undefined)
    if (parentId === undefined && options.nestOnly?.(current.id)) {
      announcement.value = `${name(current.id)} : aucun changement. Déposez-le sur une ligne pour en faire un sous-élément.`
      return
    }
    announcement.value = current.target
      ? `${name(current.id)} devient un sous-élément de ${name(current.target)}.`
      : current.detach
        ? `${name(current.id)} devient un élément de premier niveau.`
        : current.ids?.length
          ? `${current.ids.length} éléments déplacés vers ${zoneName(current.zone)}.`
          : `${name(current.id)} déplacé vers ${zoneName(current.zone)}, position ${current.index + 1}.`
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

  /** Le double se redresse et s'efface au lieu de disparaître d'un coup (sauf démontage). */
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
    if (target.closest(INTERACTIVE)) return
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

  /** Identifiants des lignes d'une zone, dans l'ordre d'affichage, sans les lignes déplacées. */
  function rowIds(zone: string, moving: Set<string>) {
    return [...(zoneElement(zone)?.querySelectorAll<HTMLElement>('[data-dnd-id]') ?? [])]
      .map((element) => element.dataset.dndId ?? '')
      .filter((rowId) => rowId && !moving.has(rowId))
  }

  /**
   * Maj+→ : l'élément devient l'enfant de la ligne qui le précède ; Maj+← : il remonte d'un niveau.
   * Renvoie l'état de dépôt visé, ou `null` (avec une annonce) quand ce n'est pas possible.
   */
  function nestStep(current: Grabbed, direction: 1 | -1): Grabbed | null {
    const ids = current.ids ?? [current.id]
    if (direction === 1) {
      const target = rowIds(current.zone, new Set(ids))[current.index - 1]
      if (!target || !ids.every((id) => options.nestable?.(id, target))) {
        announcement.value = target
          ? `${name(current.id)} ne peut pas devenir un sous-élément de ${name(target)}.`
          : `${name(current.id)} n’a pas de ligne précédente pour devenir un sous-élément.`
        return null
      }
      announcement.value = `${name(current.id)} deviendra un sous-élément de ${name(target)}. Espace pour confirmer, Échap pour annuler.`
      return { ...current, intent: 'child', target, detach: undefined }
    }
    const parent = options.outdent?.(current.id)
    if (parent === null || parent === undefined) {
      announcement.value = `${name(current.id)} n’a pas de parent à quitter.`
      return null
    }
    announcement.value = parent
      ? `${name(current.id)} remontera d’un niveau : sous-élément de ${name(parent)}. Espace pour confirmer, Échap pour annuler.`
      : `${name(current.id)} deviendra un élément de premier niveau. Espace pour confirmer, Échap pour annuler.`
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
      // Sans saisie préalable : Maj+→ / Maj+← appliquent directement le lien, comme une indentation.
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
          `${ids.length > 1 ? `${ids.length} éléments saisis` : `${name(id)} saisi`}, position ${index + 1} dans ${zoneName(zone)}. ` +
          'Flèches pour déplacer, ' +
          (options.nestable
            ? 'Maj+flèche droite pour devenir sous-élément de la ligne précédente, Maj+flèche gauche pour remonter d’un niveau, '
            : '') +
          'Espace pour déposer, Échap pour annuler.'
      }
      return
    }
    if (event.key === 'Escape') {
      event.preventDefault()
      grabbed.value = null
      announcement.value = `Déplacement de ${name(id)} annulé.`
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
    announcement.value = `${name(id)}, ${zoneName(nextZone)}, position ${index + 1}.`
  }

  /** Attributes to bind on every draggable item. */
  function itemProps(id: string, zone: string) {
    return {
      'data-dnd-id': id,
      'aria-roledescription': draggable(id) ? 'élément déplaçable' : undefined,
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

  /** Vrai pour la ligne qui deviendrait le parent si on relâchait maintenant. */
  const isChildTarget = (id: string) => grabbed.value?.target === id

  // Au pointeur, l'annonce suit la ligne visée : le lecteur d'écran sait où l'élément tombera.
  watch(
    () => grabbed.value?.target,
    (target) => {
      if (target && grabbed.value?.pointer)
        announcement.value = `${name(grabbed.value.id)} deviendra un sous-élément de ${name(target)}.`
    },
  )

  onBeforeUnmount(() => cleanup(false))

  return { grabbed, announcement, itemProps, zoneProps, indicatorAt, isChildTarget }
}
