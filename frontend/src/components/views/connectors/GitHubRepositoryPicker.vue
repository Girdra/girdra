<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'

import InlineAlert from '@/components/ds/InlineAlert.vue'
import SelectField from '@/components/ds/SelectField.vue'
import SkeletonRow from '@/components/ds/SkeletonRow.vue'
import Button from '@/components/ui/Button.vue'
import Input from '@/components/ui/Input.vue'
import Modal from '@/components/ui/Modal.vue'
import { Checkbox } from '@/components/ui/checkbox'
import { api, ApiError } from '@/lib/api'
import type { Connector, GitHubConnectorInstallation, GitHubConnectorRepository } from '@/types/api'

/** Installation et dépôts autorisés ; les dépôts déjà connectés sont cochés d'avance. */
const props = defineProps<{ connector: Connector }>()
const emit = defineEmits<{ close: []; saved: [] }>()

const installations = ref<GitHubConnectorInstallation[]>([])
const repositories = ref<GitHubConnectorRepository[]>([])
const installationId = ref<number | null>(null)
const selected = ref(new Set<string>())
const search = ref('')
const loading = ref(true)
const saving = ref(false)
const error = ref('')

const connected = (props.connector.config.repositories ?? '')
  .split(',')
  .map((value) => value.trim())
  .filter(Boolean)
const isConnected = (fullName: string) =>
  connected.some((value) => value.toLowerCase() === fullName.toLowerCase())

const installationOptions = computed(() =>
  installations.value.map((installation) => ({
    value: String(installation.id),
    label: `${installation.login} (${installation.id})`,
  })),
)
const visible = computed(() => {
  const text = search.value.trim().toLowerCase()
  return repositories.value.filter((value) => value.fullName.toLowerCase().includes(text))
})
/** Dépôts connectés que cet enregistrement retirerait. */
const removed = computed(() => {
  const kept = new Set([...selected.value].map((value) => value.toLowerCase()))
  return connected.filter((value) => !kept.has(value.toLowerCase()))
})

function toggle(fullName: string, checked: boolean) {
  const next = new Set(selected.value)
  if (checked) next.add(fullName)
  else next.delete(fullName)
  selected.value = next
}

async function selectInstallation(id: number) {
  installationId.value = id
  repositories.value = []
  selected.value = new Set()
  loading.value = true
  error.value = ''
  try {
    repositories.value = await api.githubConnectorRepositories(props.connector.id, id)
    selected.value = new Set(
      repositories.value.map((value) => value.fullName).filter((name) => isConnected(name)),
    )
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'Dépôts GitHub indisponibles.'
  } finally {
    loading.value = false
  }
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    installations.value = await api.githubConnectorInstallations(props.connector.id)
    const current =
      installations.value.find(
        (value) => String(value.id) === props.connector.config.installationId,
      ) ?? (installations.value.length === 1 ? installations.value[0] : undefined)
    if (current) await selectInstallation(current.id)
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'Installations GitHub indisponibles.'
  } finally {
    loading.value = false
  }
}

async function save() {
  if (saving.value || installationId.value === null || selected.value.size === 0) return
  saving.value = true
  error.value = ''
  try {
    await api.configureGitHubConnector(props.connector.id, {
      version: props.connector.version,
      installationId: installationId.value,
      repositories: [...selected.value],
    })
    emit('saved')
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 409) {
      error.value = 'Le connecteur a été modifié ailleurs. Rechargez la page.'
    } else {
      error.value = cause instanceof Error ? cause.message : 'Configuration impossible.'
    }
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>

<template>
  <Modal
    open
    placement="right"
    title="Choisir l’installation et les dépôts"
    description="Girdra n’utilise que les dépôts cochés et accessibles à cette installation."
    @close="emit('close')"
  >
    <form class="grid gap-4" @submit.prevent="save">
      <div v-if="installations.length > 1" class="ds-body-sm grid gap-1">
        Installation GitHub
        <SelectField
          :model-value="installationId === null ? '' : String(installationId)"
          :options="installationOptions"
          :disabled="loading || saving"
          placeholder="Sélectionner une installation"
          aria-label="Installation GitHub"
          @update:model-value="$event && selectInstallation(Number($event))"
        />
      </div>
      <SkeletonRow v-if="loading" :count="4" />
      <template v-else-if="repositories.length">
        <Input
          v-if="repositories.length > 10"
          v-model="search"
          type="search"
          placeholder="Rechercher un dépôt"
          aria-label="Rechercher un dépôt"
        />
        <fieldset :disabled="saving">
          <legend class="ds-caption mb-1 text-fg-secondary">
            {{ selected.size }} sur {{ repositories.length }} sélectionné{{
              selected.size > 1 ? 's' : ''
            }}
          </legend>
          <label
            v-for="repository in visible"
            :key="repository.id"
            class="ds-body-sm flex min-h-9 cursor-pointer items-center gap-2 pointer-coarse:py-1"
          >
            <Checkbox
              :model-value="selected.has(repository.fullName)"
              :aria-label="repository.fullName"
              @update:model-value="toggle(repository.fullName, $event === true)"
            />
            <span class="min-w-0 break-words">{{ repository.fullName }}</span>
            <span v-if="repository.private" class="ds-caption text-fg-secondary">privé</span>
          </label>
          <p v-if="visible.length === 0" class="ds-body-sm text-fg-secondary">
            Aucun dépôt ne correspond.
          </p>
        </fieldset>
      </template>
      <p v-else-if="!error && installationId !== null" class="ds-body-sm text-fg-secondary">
        Aucun dépôt accessible. Donnez accès à des dépôts dans les réglages de l’installation sur
        GitHub.
      </p>

      <div
        class="sticky -bottom-4 -mx-4 -mb-4 grid gap-2 border-t bg-background p-4 sm:-bottom-5 sm:-mx-5 sm:-mb-5 sm:px-5"
      >
        <InlineAlert v-if="error" variant="error">{{ error }}</InlineAlert>
        <p
          v-else-if="!loading && installationId !== null && removed.length"
          class="ds-body-sm text-fg-warning"
          role="status"
        >
          {{ removed.length }} dépôt{{ removed.length > 1 ? 's' : '' }} ne ser{{
            removed.length > 1 ? 'ont' : 'a'
          }}
          plus suivi{{ removed.length > 1 ? 's' : '' }} : {{ removed.slice(0, 3).join(', ')
          }}{{ removed.length > 3 ? '…' : '' }}
        </p>
        <div class="flex justify-end gap-2">
          <Button variant="ghost" @click="emit('close')">Annuler</Button>
          <Button type="submit" :disabled="saving || loading || selected.size === 0">
            {{ saving ? 'Enregistrement…' : 'Enregistrer les dépôts' }}
          </Button>
        </div>
      </div>
    </form>
  </Modal>
</template>
