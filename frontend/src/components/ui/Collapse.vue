<script setup lang="ts">
/**
 * Replie et déplie son contenu (`v-if` ou `v-show` sur l'enfant) en animant la hauteur : le
 * contenu qui suit glisse au lieu de sauter. Sans mouvement si l'utilisateur a demandé de réduire
 * les animations ou si le navigateur ne sait pas animer.
 */
const DURATION = 200
const EASING = 'cubic-bezier(0.22, 1, 0.36, 1)'

const animated = (element: Element) =>
  typeof (element as HTMLElement).animate === 'function' &&
  !window.matchMedia?.('(prefers-reduced-motion: reduce)').matches

function run(element: Element, from: string, to: string, done: () => void) {
  const target = element as HTMLElement
  if (!animated(target)) return done()
  const previous = target.style.overflow
  target.style.overflow = 'hidden'
  const finish = () => {
    target.style.overflow = previous
    done()
  }
  const animation = target.animate(
    [
      { height: from, opacity: from === '0px' ? 0 : 1 },
      { height: to, opacity: to === '0px' ? 0 : 1 },
    ],
    { duration: DURATION, easing: EASING },
  )
  animation.onfinish = finish
  animation.oncancel = finish
}

const enter = (element: Element, done: () => void) =>
  run(element, '0px', `${(element as HTMLElement).scrollHeight}px`, done)
const leave = (element: Element, done: () => void) =>
  run(element, `${(element as HTMLElement).offsetHeight}px`, '0px', done)
</script>

<template>
  <Transition :css="false" @enter="enter" @leave="leave">
    <slot />
  </Transition>
</template>
