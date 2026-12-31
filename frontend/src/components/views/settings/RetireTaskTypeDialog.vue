<script setup lang="ts">
import { ref, watch } from 'vue'
import Button from '@/components/ui/Button.vue'
import Modal from '@/components/ui/Modal.vue'
import SelectField from '@/components/ds/SelectField.vue'
import type { TaskType } from '@/lib/api'

const props = defineProps<{
  open: boolean
  source: Pick<TaskType, 'id' | 'name' | 'defaultForLists'> | null
  targets: TaskType[]
  unconfiguredSource?: boolean
  busy?: boolean
  error?: string
}>()
const emit = defineEmits<{ close: []; submit: [targetTypeId: string] }>()
const targetTypeId = ref('')

watch(
  () => [props.open, props.source?.id] as const,
  ([open]) => {
    if (open) targetTypeId.value = ''
  },
  { immediate: true },
)

const options = () => props.targets.map((type) => ({ value: type.id, label: type.name }))
function submit() {
  if (
    !targetTypeId.value ||
    props.busy ||
    !props.targets.some((type) => type.id === targetTypeId.value)
  )
    return
  emit('submit', targetTypeId.value)
}
</script>

<template>
  <Modal
    :open="open"
    :title="
      unconfiguredSource
        ? `Mapper la valeur de base « ${source?.name ?? ''} »`
        : `Retirer le type « ${source?.name ?? ''} »`
    "
    :description="
      unconfiguredSource
        ? 'Cette valeur historique n’est pas un type configuré ; ses références seront transférées.'
        : 'Le type sera archivé après le transfert et pourra être restauré.'
    "
    @close="emit('close')"
  >
    <form class="space-y-4" @submit.prevent="submit">
      <p class="ds-body-sm text-fg-secondary">
        Les items des listes gérées, modèles, commandes de création, filtres enregistrés et règles
        de workflows de cet espace seront mis à jour vers le type choisi. Les statuts et les autres
        données des items seront conservés ; les listes projetées restent en lecture seule.
      </p>
      <p v-if="!targets.length" class="ds-body-sm text-fg-secondary" role="status">
        Créez un autre type actif dans cet espace avant de retirer celui-ci.
      </p>
      <label class="grid gap-1 text-sm">
        Type de remplacement
        <SelectField
          v-model="targetTypeId"
          :options="options()"
          placeholder="Choisir un type"
          aria-label="Type de remplacement"
          :disabled="busy || !targets.length"
        />
      </label>
      <p v-if="source?.defaultForLists" class="ds-caption text-fg-secondary">
        Le type choisi deviendra le type proposé par défaut.
      </p>
      <p v-if="error" role="alert" class="text-sm text-fg-danger">{{ error }}</p>
      <div class="flex justify-end gap-2">
        <Button variant="outline" type="button" @click="emit('close')">Annuler</Button>
        <Button type="submit" :disabled="busy || !targetTypeId || !targets.length">
          {{
            busy
              ? 'Transfert…'
              : unconfiguredSource
                ? 'Mapper et remplacer'
                : 'Transférer et retirer'
          }}
        </Button>
      </div>
    </form>
  </Modal>
</template>
