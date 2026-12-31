<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import {
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
} from 'reka-ui'
import { X } from '@lucide/vue'
import { cn } from '@/lib/utils'
import Button from './Button.vue'
import NonModalContent from './NonModalContent.vue'
import { useResizablePanel } from '@/composables/useResizablePanel'

const props = defineProps<{
  open: boolean
  title: string
  description?: string
  stacked?: boolean
  /** Le contenu extérieur reste interactif et accessible au clavier. */
  nonModal?: boolean
  /** Active la poignée et mémorise la largeur sous cette clé. */
  resizeKey?: string
  size?: 'default' | 'wide' | 'fullscreen'
  placement?: 'center' | 'right'
  /** Le contenu fournit son propre en-tête : le titre reste lisible par les lecteurs d'écran seulement. */
  bare?: boolean
  /** Largeur de travail avec un volet secondaire, pour un panneau latéral. */
  roomy?: boolean
  /** Un clic à l'extérieur ne ferme pas la fenêtre (changements en attente, conflit) ; Échap et « Fermer » restent possibles. */
  persistent?: boolean
}>()
const emit = defineEmits<{ close: [] }>()
const resize = useResizablePanel(() => props.resizeKey)

const FOCUSABLE =
  'a[href], button:not([disabled]), input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'

const content = ref<HTMLElement | null>(null)
const panel = ref<{ $el: HTMLElement } | null>(null)

const isRendered = (element: HTMLElement) => {
  const style = getComputedStyle(element)
  return style.display !== 'none' && style.visibility !== 'hidden'
}

/** Moves focus into the dialog: the field marked `autofocus`, else the first control of its body. */
function focusInside(event: Event) {
  event.preventDefault()
  const candidate = panel.value?.$el
  const root = candidate instanceof HTMLElement ? candidate : null
  const target =
    root?.querySelector<HTMLElement>('[autofocus], [data-autofocus]') ??
    [...(content.value?.querySelectorAll<HTMLElement>(FOCUSABLE) ?? [])].find(isRendered) ??
    root
  target?.focus()
}

// reka-ui masque aux lecteurs d'écran (aria-hidden) tout ce qui n'est pas la fenêtre montée en dernier.
// Une fenêtre empilée ouverte en même temps que celle du dessous serait donc masquée : on la monte
// un cycle plus tard pour qu'elle reste la dernière.
const mounted = ref(!props.stacked || !props.open)
watch(
  () => [props.open, props.stacked] as const,
  async ([open, stacked]) => {
    if (!open || !stacked) {
      mounted.value = !stacked || !open
      return
    }
    await nextTick()
    await new Promise((resolve) => setTimeout(resolve, 0))
    mounted.value = true
  },
  { immediate: true },
)

function onOpenChange(open: boolean) {
  if (!open) emit('close')
}
</script>

<template>
  <!-- Racine unique : le contenu est téléporté, il ne reste ici qu'un nœud neutre. -->
  <div class="contents">
    <DialogRoot :modal="!props.nonModal" :open="props.open && mounted" @update:open="onOpenChange">
      <DialogPortal force-mount>
        <DialogOverlay
          v-if="!props.nonModal"
          :class="
            cn(
              'fixed inset-0 bg-black/55 data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:animate-in data-[state=open]:fade-in-0',
              props.stacked ? 'z-60' : 'z-50',
            )
          "
        />
        <component
          :is="props.nonModal ? NonModalContent : DialogContent"
          ref="panel"
          v-bind="{
            ...(props.nonModal
              ? { open: props.open && mounted, onClose: () => emit('close') }
              : {}),
            ...(props.description ? {} : { 'aria-describedby': undefined }),
          }"
          :aria-label="props.title"
          :style="
            props.resizeKey && props.placement === 'right'
              ? { width: `min(${resize.width.value}px, 100vw)` }
              : undefined
          "
          :class="
            cn(
              'fixed flex max-h-dvh w-full flex-col overflow-hidden border bg-background shadow-lg outline-none duration-200 data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:animate-in data-[state=open]:fade-in-0',
              props.stacked ? 'z-60' : 'z-50',
              props.nonModal && 'transition-[opacity,transform]',
              props.size === 'fullscreen'
                ? 'inset-0 h-dvh max-w-none rounded-none'
                : props.placement === 'right'
                  ? cn(
                      'inset-y-0 right-0 h-dvh max-w-full rounded-none data-[state=closed]:slide-out-to-right data-[state=open]:slide-in-from-right',
                      props.roomy ? 'sm:w-[min(56rem,92vw)]' : 'sm:w-[min(42rem,90vw)]',
                    )
                  : cn(
                      'inset-x-0 bottom-0 rounded-t-2xl data-[state=closed]:slide-out-to-bottom data-[state=open]:slide-in-from-bottom sm:inset-x-auto sm:bottom-auto sm:left-1/2 sm:top-1/2 sm:max-h-[90dvh] sm:-translate-x-1/2 sm:-translate-y-1/2 sm:rounded-xl sm:data-[state=closed]:zoom-out-95 sm:data-[state=open]:zoom-in-95 sm:data-[state=closed]:slide-out-to-bottom-0 sm:data-[state=open]:slide-in-from-bottom-0',
                      props.size === 'wide' ? 'sm:max-w-6xl' : 'sm:max-w-2xl',
                    ),
            )
          "
          @open-auto-focus="focusInside"
          @pointer-down-outside="
            (event: Event) => (props.persistent || props.nonModal) && event.preventDefault()
          "
          @interact-outside="
            (event: Event) => (props.persistent || props.nonModal) && event.preventDefault()
          "
        >
          <div
            v-if="props.resizeKey && props.placement === 'right'"
            role="separator"
            aria-label="Largeur du panneau latéral"
            aria-orientation="vertical"
            tabindex="0"
            :aria-valuemin="resize.min.value"
            :aria-valuemax="resize.max.value"
            :aria-valuenow="resize.width.value"
            class="absolute inset-y-0 left-0 z-20 hidden w-2 touch-none cursor-col-resize hover:bg-bg-brand/30 focus-visible:bg-bg-brand/30 focus-visible:outline-none md:block"
            @pointerdown="resize.start"
            @pointermove="resize.move"
            @pointerup="resize.end"
            @pointercancel="resize.end"
            @lostpointercapture="resize.end"
            @keydown="resize.keydown"
          />
          <DialogTitle v-if="bare" class="sr-only">{{ props.title }}</DialogTitle>
          <DialogDescription v-if="bare && props.description" class="sr-only">
            {{ props.description }}
          </DialogDescription>
          <header
            v-if="!bare"
            class="flex shrink-0 items-start justify-between gap-4 border-b bg-background p-4 sm:p-5"
          >
            <div class="min-w-0">
              <DialogTitle class="text-xl font-semibold">{{ props.title }}</DialogTitle>
              <DialogDescription
                v-if="props.description"
                class="mt-1 text-sm text-muted-foreground"
              >
                {{ props.description }}
              </DialogDescription>
            </div>
            <DialogClose as-child>
              <Button variant="ghost" size="icon" class="shrink-0" aria-label="Fermer"
                ><X class="size-5"
              /></Button>
            </DialogClose>
          </header>
          <div
            ref="content"
            :class="
              cn(
                'relative min-h-0 flex-1 overflow-y-auto overscroll-contain',
                bare ? '' : 'p-4 sm:p-5',
              )
            "
          >
            <slot />
          </div>
        </component>
      </DialogPortal>
    </DialogRoot>
  </div>
</template>
