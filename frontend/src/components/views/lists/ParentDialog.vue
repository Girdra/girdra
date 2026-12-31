<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import Button from '@/components/ui/Button.vue'
import Modal from '@/components/ui/Modal.vue'
import type { OrganizationItem } from '@/lib/api'
import { ancestorsOf, descendantIds, type ParentChoice } from '@/lib/hierarchy'
import { itemTitle } from '@/lib/listViews'

/**
 * Choix du parent d'un item : l'arbre de la liste, ou aucun (l'item redevient racine). Les choix
 * qui créeraient un cycle restent visibles mais désactivés, avec leur raison ; l'aperçu dit où
 * l'élément et ses sous-éléments se retrouveront.
 */
const props = defineProps<{
  open: boolean
  item: OrganizationItem | null
  choices: ParentChoice[]
  busy?: boolean
  /** Ouverte au-dessus d'une autre fenêtre (le panneau d'un élément). */
  stacked?: boolean
}>()
const emit = defineEmits<{ close: []; submit: [parentId: string] }>()

const SEARCH_FROM = 8
const selected = ref('')
const query = ref('')
const current = computed(() => props.item?.parentId ?? '')

watch(
  () => props.open,
  (open) => {
    if (open) {
      selected.value = current.value
      query.value = ''
    }
  },
  { immediate: true },
)

const visible = computed(() => {
  const needle = query.value.trim().toLowerCase()
  return needle
    ? props.choices.filter((choice) => itemTitle(choice.item).toLowerCase().includes(needle))
    : props.choices
})
const pool = computed(() => props.choices.map((choice) => choice.item))
const target = computed(() => props.choices.find((choice) => choice.item.id === selected.value))
const path = computed(() => {
  const parent = target.value?.item
  if (!parent) return []
  return [...ancestorsOf(pool.value, parent).reverse(), parent].map(itemTitle)
})
const subtree = computed(() => (props.item ? descendantIds(pool.value, props.item.id).size : 0))
const preview = computed(() => {
  if (!props.item) return ''
  if (!selected.value) return 'L’élément deviendra un élément racine de la liste.'
  const depth = path.value.length
  const children = subtree.value
    ? ` avec ${subtree.value} sous-élément${subtree.value > 1 ? 's' : ''}`
    : ''
  return `Niveau ${depth}${children}, sous ${path.value.join(' › ')}.`
})
const optionClass =
  'flex cursor-pointer items-center gap-2 rounded-md border px-3 py-2 text-sm has-[:checked]:border-primary has-[:checked]:bg-accent has-[:disabled]:cursor-not-allowed has-[:disabled]:opacity-60 has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring'
</script>

<template>
  <Modal
    :open="open"
    :title="item ? `Parent de ${itemTitle(item)}` : 'Parent'"
    description="L’élément garde tous ses attributs ; seul son rattachement change."
    :stacked="stacked"
    @close="emit('close')"
  >
    <form class="space-y-4" @submit.prevent="selected !== current && emit('submit', selected)">
      <label v-if="choices.length >= SEARCH_FROM" class="block">
        <span class="sr-only">Rechercher un parent</span>
        <input
          v-model="query"
          type="search"
          placeholder="Rechercher un parent"
          class="ds-body-sm h-8 w-full rounded-lg border border-line-input bg-surface px-2 focus-visible:shadow-focus focus-visible:outline-none"
        />
      </label>
      <div role="radiogroup" aria-label="Parent" class="grid max-h-80 gap-1.5 overflow-y-auto">
        <label :class="optionClass">
          <input v-model="selected" type="radio" name="parent" value="" class="sr-only" />
          <span class="min-w-0 flex-1 truncate">Aucun parent (élément racine)</span>
          <span v-if="!current" class="text-xs text-muted-foreground">Actuel</span>
        </label>
        <label
          v-for="choice in visible"
          :key="choice.item.id"
          :class="optionClass"
          :style="query ? undefined : { marginLeft: `${Math.min(choice.level, 6) * 12}px` }"
        >
          <input
            v-model="selected"
            type="radio"
            name="parent"
            :value="choice.item.id"
            :disabled="Boolean(choice.reason)"
            :aria-describedby="choice.reason ? `parent-reason-${choice.item.id}` : undefined"
            class="sr-only"
          />
          <span class="min-w-0 flex-1">
            <span class="block truncate" :title="itemTitle(choice.item)">{{
              itemTitle(choice.item)
            }}</span>
            <span
              v-if="choice.reason"
              :id="`parent-reason-${choice.item.id}`"
              class="ds-caption block text-fg-tertiary"
              >{{ choice.reason }}</span
            >
          </span>
          <span v-if="choice.item.id === current" class="text-xs text-muted-foreground"
            >Actuel</span
          >
        </label>
        <p v-if="!visible.length" class="text-sm text-muted-foreground">
          {{ query ? 'Aucun élément ne correspond.' : 'Aucun autre élément dans cette liste.' }}
        </p>
      </div>
      <p v-if="selected !== current" role="status" class="ds-body-sm break-words text-fg-secondary">
        {{ preview }}
      </p>
      <div class="flex justify-end gap-2">
        <Button variant="outline" @click="emit('close')">Annuler</Button>
        <Button type="submit" :disabled="busy || selected === current">
          {{ busy ? 'Enregistrement…' : 'Enregistrer' }}
        </Button>
      </div>
    </form>
  </Modal>
</template>
