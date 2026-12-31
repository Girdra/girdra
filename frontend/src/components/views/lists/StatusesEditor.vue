<script setup lang="ts">
import SelectField from '@/components/ds/SelectField.vue'
import { computed, ref, watch } from 'vue'
import { ArrowDown, ArrowUp, Plus, Trash2 } from '@lucide/vue'
import Modal from '@/components/ui/Modal.vue'
import type { ListStatus, StatusSet } from '@/lib/api'
import { STATUS_COLORS, statusColor } from '@/lib/board'

/** Jeu enregistré sur une autre liste : il s'applique ici sans être recopié. */
type SharedStatusSet = { listId: string; listName: string; set: StatusSet }

const props = defineProps<{
  statuses: ListStatus[]
  statusSets?: StatusSet[]
  /** Jeux enregistrés depuis les autres listes, proposés à l'application. */
  otherStatusSets?: SharedStatusSet[]
  busy?: boolean
  error?: string
}>()
const emit = defineEmits<{
  save: [
    statuses: Array<Omit<ListStatus, 'id'> & { id?: string }>,
    statusSets: StatusSet[],
    statusMapping?: Record<string, string>,
  ]
}>()

const GROUPS: Array<{ value: ListStatus['group']; label: string }> = [
  { value: 'active', label: 'Actif' },
  { value: 'done', label: 'Fini' },
  { value: 'closed', label: 'Fermé (abandonné)' },
]

const draft = ref<ListStatus[]>([])
const setName = ref('')
const selectedSet = ref('')
const mappingSet = ref<StatusSet | null>(null)
const mapping = ref<Record<string, string>>({})
watch(
  () => props.statuses,
  (statuses) => (draft.value = statuses.map((status) => ({ ...status }))),
  { immediate: true },
)

// Every saved set is offered, whichever list it was saved from.
const choices = computed(() => [
  ...(props.statusSets ?? []).map((set) => ({ key: `own:${set.id}`, label: set.name, set })),
  ...(props.otherStatusSets ?? []).map(({ listId, listName, set }) => ({
    key: `${listId}:${set.id}`,
    label: `${set.name} (${listName})`,
    set,
  })),
])
const selectedChoice = computed(() =>
  choices.value.find((choice) => choice.key === selectedSet.value),
)

const problem = computed(() => {
  const names = draft.value.map((status) => status.name.trim().toLocaleLowerCase('fr'))
  if (!draft.value.length) return 'Gardez au moins un statut.'
  if (names.some((name) => !name)) return 'Chaque statut doit avoir un nom.'
  if (new Set(names).size !== names.length) return 'Deux statuts portent le même nom.'
  if (!draft.value.some((status) => status.group === 'active'))
    return 'Gardez au moins un statut « Actif » pour commencer le travail.'
  return ''
})
const changed = computed(
  () =>
    JSON.stringify(draft.value) !== JSON.stringify(props.statuses) || Boolean(setName.value.trim()),
)

function add() {
  draft.value.push({
    id: '',
    name: `Statut ${draft.value.length + 1}`,
    color: 'gray',
    group: 'active',
  })
}
function remove(index: number) {
  draft.value.splice(index, 1)
}
function move(index: number, by: number) {
  const target = index + by
  if (target < 0 || target >= draft.value.length) return
  const [moved] = draft.value.splice(index, 1)
  draft.value.splice(target, 0, moved!)
}
function save() {
  if (problem.value) return
  const statuses = draft.value.map(({ id, ...status }) => ({
    ...status,
    name: status.name.trim(),
    ...(id ? { id } : {}),
  }))
  let sets = [...(props.statusSets ?? [])]
  if (setName.value.trim()) {
    const existing = sets.find(
      (set) => set.name.toLocaleLowerCase('fr') === setName.value.trim().toLocaleLowerCase('fr'),
    )
    const set: StatusSet = {
      id: existing?.id ?? crypto.randomUUID(),
      name: setName.value.trim(),
      statuses: statuses.map((status) => ({ ...status, id: status.id ?? crypto.randomUUID() })),
    }
    sets = existing ? sets.map((entry) => (entry.id === existing.id ? set : entry)) : [...sets, set]
    setName.value = ''
  }
  emit('save', statuses, sets)
}
function openSet(set: StatusSet | undefined) {
  if (!set) return
  const sameName = (a: string, b: string) =>
    a.trim().toLocaleLowerCase('fr') === b.trim().toLocaleLowerCase('fr')
  mappingSet.value = set
  mapping.value = Object.fromEntries(
    props.statuses
      .filter((status) => !set.statuses.some((candidate) => candidate.id === status.id))
      .map((status) => [
        status.name,
        set.statuses.find((candidate) => sameName(candidate.name, status.name))?.name ??
          set.statuses.find((candidate) => candidate.group === status.group)?.name ??
          set.statuses[0]?.name ??
          '',
      ]),
  )
}
function applySet() {
  if (!mappingSet.value) return
  const next = mappingSet.value.statuses
  const statusMapping = { ...mapping.value }
  mappingSet.value = null
  emit(
    'save',
    next.map(({ id, ...status }) => ({ ...status, ...(id ? { id } : {}) })),
    props.statusSets ?? [],
    statusMapping,
  )
}
</script>

<template>
  <form class="space-y-3" aria-label="Statuts de la liste" @submit.prevent="save">
    <p class="text-sm text-muted-foreground">
      Les statuts forment les colonnes du Board, dans cet ordre. Renommer un statut met à jour ses
      éléments. Un statut retiré doit être associé à un nouveau statut.
    </p>
    <div
      v-if="choices.length"
      class="grid gap-2 rounded-md border bg-muted/20 p-3 sm:grid-cols-[1fr_auto]"
    >
      <label class="grid gap-1 text-sm">
        Jeu de statuts enregistré
        <SelectField
          v-model="selectedSet"
          aria-label="Jeu de statuts enregistré"
          :options="[
            { value: '', label: 'Choisir un jeu' },
            ...choices.map((choice) => ({ value: choice.key, label: choice.label })),
          ]"
        />
      </label>
      <button
        type="button"
        class="self-end rounded-md border px-3 py-1.5 text-sm hover:bg-muted"
        :disabled="!selectedSet"
        @click="openSet(selectedChoice?.set)"
      >
        Appliquer avec mapping
      </button>
    </div>
    <ul class="space-y-2">
      <li
        v-for="(status, index) in draft"
        :key="status.id || `new-${index}`"
        class="flex flex-wrap items-center gap-2 rounded-md border p-2"
      >
        <span
          aria-hidden="true"
          class="size-3 shrink-0 rounded-full"
          :style="{ backgroundColor: statusColor(status.color) || '#94a3b8' }"
        />
        <input
          v-model="status.name"
          :aria-label="`Nom du statut ${index + 1}`"
          maxlength="40"
          class="min-w-0 flex-1 rounded-md border bg-background px-2 py-1 text-sm"
        />
        <SelectField
          v-model="status.color"
          :aria-label="`Couleur de ${status.name}`"
          class="w-auto"
          :options="STATUS_COLORS.map((color) => ({ value: color.name, label: color.label }))"
        />
        <SelectField
          v-model="status.group"
          :aria-label="`Sens de ${status.name}`"
          class="w-auto"
          :options="GROUPS"
        />
        <span class="flex items-center">
          <button
            type="button"
            class="rounded p-1.5 hover:bg-muted disabled:opacity-30"
            :disabled="index === 0"
            :aria-label="`Monter ${status.name}`"
            @click="move(index, -1)"
          >
            <ArrowUp class="size-4" aria-hidden="true" />
          </button>
          <button
            type="button"
            class="rounded p-1.5 hover:bg-muted disabled:opacity-30"
            :disabled="index === draft.length - 1"
            :aria-label="`Descendre ${status.name}`"
            @click="move(index, 1)"
          >
            <ArrowDown class="size-4" aria-hidden="true" />
          </button>
          <button
            type="button"
            class="rounded p-1.5 text-destructive hover:bg-muted disabled:opacity-30"
            :disabled="draft.length <= 1"
            :aria-label="`Supprimer ${status.name}`"
            @click="remove(index)"
          >
            <Trash2 class="size-4" aria-hidden="true" />
          </button>
        </span>
      </li>
    </ul>
    <button
      type="button"
      class="inline-flex items-center gap-1.5 rounded-md border px-3 py-1.5 text-sm hover:bg-muted"
      :disabled="draft.length >= 20"
      @click="add"
    >
      <Plus class="size-4" aria-hidden="true" /> Ajouter un statut
    </button>
    <div class="flex flex-wrap items-end gap-2 rounded-md border bg-muted/20 p-3">
      <label class="grid flex-1 gap-1 text-sm">
        Nom du jeu à enregistrer (facultatif)
        <input v-model="setName" class="rounded-md border bg-background px-2 py-1.5" />
      </label>
      <span class="text-xs text-muted-foreground"
        >Le jeu reprend l'ordre et les couleurs actuels.</span
      >
    </div>
    <p v-if="problem || error" role="alert" class="text-sm text-destructive">
      {{ problem || error }}
    </p>
    <button
      type="submit"
      :disabled="busy || !!problem || !changed"
      class="rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground disabled:opacity-50"
    >
      {{ busy ? 'Enregistrement…' : 'Enregistrer les statuts' }}
    </button>
  </form>
  <Modal
    :open="Boolean(mappingSet)"
    title="Associer les anciens statuts"
    description="Les tâches portant un statut retiré seront déplacées vers le statut choisi."
    @close="mappingSet = null"
  >
    <div class="space-y-4">
      <label v-for="status in statuses" :key="status.id" class="grid gap-1 text-sm">
        {{ status.name }}
        <SelectField
          :model-value="mapping[status.name] ?? ''"
          @update:model-value="mapping[status.name] = $event"
          :aria-label="`Nouveau statut pour ${status.name}`"
          :options="
            (mappingSet?.statuses ?? []).map((candidate) => ({
              value: candidate.name,
              label: candidate.name,
            }))
          "
        />
      </label>
      <div class="flex justify-end gap-2">
        <button
          type="button"
          class="rounded-md border px-3 py-2 text-sm"
          @click="mappingSet = null"
        >
          Annuler
        </button>
        <button
          type="button"
          class="rounded-md bg-primary px-3 py-2 text-sm text-primary-foreground"
          @click="applySet"
        >
          Appliquer le jeu
        </button>
      </div>
    </div>
  </Modal>
</template>
