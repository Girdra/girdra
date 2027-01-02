<script setup lang="ts">
import { nextTick, ref, useId, watch } from 'vue'
import {
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
} from 'reka-ui'
import { X } from '@/components/icons'
import { cn } from '@/lib/utils'
import Button from './Button.vue'
import NonModalContent from './NonModalContent.vue'
import { useResizablePanel } from '@/composables/useResizablePanel'
import { t } from '@/i18n'

const props = defineProps<{
  open: boolean
  title: string
  description?: string
  stacked?: boolean
  /** The content outside stays interactive and reachable with the keyboard. */
  nonModal?: boolean
  /** Enables the handle and remembers the width under this key. */
  resizeKey?: string
  size?: 'default' | 'wide' | 'fullscreen'
  placement?: 'center' | 'right'
  /** The content brings its own header: the title is only readable by screen readers. */
  bare?: boolean
  /** The title receives the first focus: for a long content that should not start in a control. */
  focusTitle?: boolean
  /** Working width with a secondary pane, for a side panel. */
  roomy?: boolean
  /**
   * A click outside does not close the dialog (pending changes, conflict); Escape and “Close” still
   * work.
   */
  persistent?: boolean
}>()
const emit = defineEmits<{ close: [] }>()
const resize = useResizablePanel(() => props.resizeKey)

const descriptionId = useId()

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

// reka-ui hides from screen readers (aria-hidden) everything except the dialog mounted last. A
// stacked dialog opened at the same time as the one below would therefore be hidden: it is mounted
// one cycle later so that it stays the last.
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
  <!-- Single root: the content is teleported, only a neutral node stays here. -->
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
            :aria-label="t('ui.panelWidth')"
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
          <DialogTitle
            v-if="bare"
            class="sr-only"
            v-bind="
              props.focusTitle
                ? {
                    tabindex: -1,
                    'data-autofocus': '',
                    // A modal dialog already announces its description.
                    'aria-describedby':
                      props.nonModal && props.description ? descriptionId : undefined,
                  }
                : {}
            "
            >{{ props.title }}</DialogTitle
          >
          <DialogDescription v-if="bare && props.description" class="sr-only">
            <span :id="descriptionId">{{ props.description }}</span>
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
              <Button variant="ghost" size="icon" class="shrink-0" :aria-label="t('common.close')"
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
