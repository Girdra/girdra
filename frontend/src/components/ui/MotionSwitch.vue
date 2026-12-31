<script setup lang="ts">
/**
 * Change de page ou de vue : l'ancienne disparaît aussitôt (aucune attente, la navigation ne
 * ralentit pas) et la nouvelle entre en fondu en montant un peu. `page` est plus ample, `view`
 * (Liste, Board, Tableau…) plus discret. Sans mouvement si l'utilisateur a demandé de réduire
 * les animations.
 *
 * Les animations passent par l'API Web Animations plutôt que par les classes `*-enter-active` :
 * Vue attend deux images avant de retirer l'élément sortant lorsqu'il détecte une transition CSS,
 * ce qui retarderait chaque changement d'écran.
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
 * La sortie est immédiate mais jamais synchrone : en mode `out-in`, Vue remonte la nouvelle page
 * dès que la sortie est finie, et ne doit pas le faire au milieu du démontage de l'ancienne.
 */
const leave = (_element: Element, done: () => void) => queueMicrotask(done)
</script>

<template>
  <Transition :css="false" mode="out-in" @enter="enter" @leave="leave">
    <slot />
  </Transition>
</template>
