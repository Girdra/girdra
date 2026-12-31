<script setup lang="ts">
/**
 * Changes the page or the view: the old one disappears at once (no wait, navigation is not slowed
 * down) and the new one fades in while moving up a little. `page` is wider, `view` (List, Board,
 * Table…) more discreet. No motion if the person asked for reduced motion. The animations use the
 * Web Animations API rather than the `*-enter-active` classes: Vue waits two frames before it
 * removes the leaving element when it detects a CSS transition, which would delay each screen
 * change.
 */
const props = withDefaults(defineProps<{ kind?: 'page' | 'view' }>(), { kind: 'view' })

const FRAMES = {
  page: [
    { opacity: 0, transform: 'translateY(8px)' },
    { opacity: 1, transform: 'none' },
  ],
  view: [
    { opacity: 0, transform: 'translateY(4px) scale(0.995)' },
    { opacity: 1, transform: 'none' },
  ],
}

function enter(element: Element, done: () => void) {
  const target = element as HTMLElement
  if (
    typeof target.animate !== 'function' ||
    window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  )
    return done()
  const animation = target.animate(FRAMES[props.kind], {
    duration: 180,
    easing: 'cubic-bezier(0.22, 1, 0.36, 1)',
  })
  animation.onfinish = done
  animation.oncancel = done
}

/**
 * The exit is immediate but never synchronous: in `out-in` mode, Vue mounts the new page as soon as
 * the exit ends, and must not do it in the middle of unmounting the old one.
 */
const leave = (_element: Element, done: () => void) => queueMicrotask(done)
</script>

<template>
  <Transition :css="false" mode="out-in" @enter="enter" @leave="leave">
    <slot />
  </Transition>
</template>
