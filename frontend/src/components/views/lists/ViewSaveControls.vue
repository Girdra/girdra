<script setup lang="ts">
import { computed, ref } from 'vue'
import { AlertCircle, Check, ChevronDown, CloudCheck, LoaderCircle, Undo2 } from '@lucide/vue'
import Button from '@/components/ui/Button.vue'
import Popover from '@/components/ui/Popover.vue'
import { Switch } from '@/components/ui/switch'
import type { AutosaveStatus } from '@/composables/useListViews'

/**
 * Enregistrement de la vue, au bout de la barre de contrôle. Sans enregistrement automatique :
 * « Vue modifiée » et « Enregistrer » apparaissent dès qu'un réglage change. Avec : un état discret
 * (« Enregistrement… », « Enregistré ») remplace le bouton. Le menu « Options » reste disponible pour
 * activer l'enregistrement automatique, enregistrer sous un autre nom ou annuler les changements.
 */
const props = defineProps<{
  dirty: boolean
  canSave: boolean
  isProtected: boolean
  autosave: boolean
  autosaveStatus?: AutosaveStatus
  busy?: boolean
}>()
const emit = defineEmits<{
  save: []
  'save-as-new': []
  revert: []
  autosave: [enabled: boolean]
}>()

const menu = ref(false)
function fromMenu(action: 'save-as-new' | 'revert') {
  menu.value = false
  if (action === 'save-as-new') emit('save-as-new')
  else emit('revert')
}
const status = computed(() => {
  switch (props.autosaveStatus) {
    case 'pending':
    case 'saving':
      return { label: 'Enregistrement…', icon: LoaderCircle, spin: true }
    case 'error':
      return { label: 'Non enregistrée', icon: AlertCircle, spin: false }
    case 'saved':
      return { label: 'Enregistrée', icon: CloudCheck, spin: false }
    default:
      return props.dirty
        ? { label: 'Enregistrement…', icon: LoaderCircle, spin: true }
        : { label: 'Enregistrement auto', icon: CloudCheck, spin: false }
  }
})
const ghost = 'h-7 border-transparent bg-transparent px-2 text-fg-secondary hover:text-foreground'
</script>

<template>
  <div class="flex items-center gap-1" role="group" aria-label="Enregistrement de la vue">
    <p
      v-if="autosave"
      class="ds-caption flex items-center gap-1 px-1 text-fg-secondary"
      role="status"
      :title="
        autosaveStatus === 'error'
          ? 'L’enregistrement automatique a échoué'
          : 'Les changements de cette vue sont enregistrés automatiquement'
      "
    >
      <component
        :is="status.icon"
        :class="['size-3.5', status.spin && 'animate-spin motion-reduce:animate-none']"
        aria-hidden="true"
      />
      <span class="max-sm:sr-only">{{ status.label }}</span>
    </p>
    <template v-else-if="dirty">
      <p
        class="ds-caption flex items-center gap-1.5 px-1 text-fg-secondary"
        role="status"
        title="Modifications non enregistrées"
      >
        <span aria-hidden="true" class="size-1.5 rounded-full bg-fg-warning" />
        <span class="font-medium max-sm:sr-only">Vue modifiée</span>
      </p>
      <Button v-if="canSave" size="sm" class="h-7" :disabled="busy" @click="emit('save')">
        <Check class="size-3.5" aria-hidden="true" />Enregistrer
      </Button>
      <Button v-else size="sm" class="h-7" :disabled="busy" @click="emit('save-as-new')">
        Enregistrer comme nouvelle vue
      </Button>
    </template>
    <Button
      v-if="autosave && autosaveStatus === 'error'"
      size="sm"
      variant="outline"
      class="h-7"
      :disabled="busy"
      @click="emit('save')"
    >
      Réessayer
    </Button>
    <Popover
      v-model:open="menu"
      label="Options d’enregistrement"
      align="end"
      panel-class="w-72"
      :trigger-class="`${ghost} max-sm:size-11 max-sm:justify-center max-sm:px-0`"
    >
      <template #trigger
        ><span class="max-xl:sr-only">Options</span
        ><ChevronDown class="size-3.5" aria-hidden="true"
      /></template>
      <div class="grid gap-1">
        <p v-if="isProtected" class="ds-caption text-fg-secondary">
          Cette vue est protégée : retirez la protection pour l’enregistrer.
        </p>
        <label
          v-if="canSave"
          class="flex min-h-9 cursor-pointer items-center justify-between gap-3 rounded px-1"
        >
          <span>
            Enregistrement automatique
            <span class="ds-caption block text-fg-tertiary">Chaque changement de cette vue.</span>
          </span>
          <Switch :model-value="autosave" @update:model-value="emit('autosave', $event)" />
        </label>
        <button
          type="button"
          class="min-h-9 rounded px-1 text-left hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none disabled:opacity-50"
          :disabled="busy"
          @click="fromMenu('save-as-new')"
        >
          Enregistrer comme nouvelle vue
        </button>
        <button
          type="button"
          class="flex min-h-9 items-center gap-2 rounded px-1 text-left hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none disabled:opacity-50"
          :disabled="!dirty"
          @click="fromMenu('revert')"
        >
          <Undo2 class="size-3.5" aria-hidden="true" />Annuler les changements
        </button>
      </div>
    </Popover>
  </div>
</template>
