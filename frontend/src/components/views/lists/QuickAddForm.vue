<script setup lang="ts">
import { onMounted, ref } from 'vue'
import SelectField from '@/components/ds/SelectField.vue'
import { listItemPrefixes } from '@/lib/api'
/** Ajout rapide d'un élément : titre, type (proposé d'après la liste) et bouton. */
defineProps<{ types: string[]; busy: boolean; defaultPrefix?: string }>()
const title = defineModel<string>('title', { required: true })
const type = defineModel<string>('type', { required: true })
const prefix = defineModel<string>('prefix', { default: '' })
const prefixes = ref<string[]>([])
onMounted(async () => {
  prefixes.value = await listItemPrefixes().catch(() => [])
})
const emit = defineEmits<{ submit: [] }>()
</script>

<template>
  <form class="flex gap-2" aria-label="Ajouter un élément" @submit.prevent="emit('submit')">
    <label class="sr-only" for="quick-add-title">Nouvel élément</label>
    <input
      id="quick-add-title"
      v-model="title"
      required
      placeholder="+ Ajouter un élément…"
      class="ds-body-sm h-8 min-w-0 flex-1 rounded-md border border-line-subtle bg-surface px-2.5 placeholder:text-fg-tertiary hover:border-line-input focus-visible:border-line-focus focus-visible:shadow-focus focus-visible:outline-none"
    />
    <label class="sr-only" for="quick-add-type">Type d’élément</label>
    <SelectField
      v-if="types.length"
      id="quick-add-type"
      v-model="type"
      aria-label="Type d’élément"
      class="hidden h-8 w-32 sm:flex"
      :options="types.map((choice) => ({ value: choice, label: choice }))"
    />
    <input
      v-else
      id="quick-add-type"
      v-model="type"
      aria-label="Type d’élément"
      class="ds-body-sm hidden h-8 w-32 rounded-md border border-line-subtle bg-surface px-2.5 sm:block"
    />
    <SelectField
      v-if="prefixes.length > 1"
      v-model="prefix"
      aria-label="Préfixe de l’élément"
      class="h-8 w-auto"
      :options="[
        { value: '', label: defaultPrefix ? `Par défaut (${defaultPrefix})` : 'Par défaut' },
        ...prefixes
          .filter((value) => value !== defaultPrefix)
          .map((value) => ({ value, label: value })),
      ]"
    />
    <button
      type="submit"
      :disabled="busy || !title.trim()"
      class="ds-button h-8 shrink-0 rounded-md bg-primary px-3 text-primary-foreground hover:bg-brand-hover disabled:opacity-50"
    >
      {{ busy ? 'Ajout…' : 'Ajouter' }}
    </button>
  </form>
</template>
