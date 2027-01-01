<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'

import InlineAlert from '@/components/ds/InlineAlert.vue'
import SkeletonRow from '@/components/ds/SkeletonRow.vue'
import Button from '@/components/ui/Button.vue'
import Input from '@/components/ui/Input.vue'
import Modal from '@/components/ui/Modal.vue'
import { Checkbox } from '@/components/ui/checkbox'
import { api, ApiError } from '@/lib/api'
import type { Connector, GitHubConnectorInstallation, GitHubConnectorRepository } from '@/types/api'
import { t } from '@/i18n'

/**
 * Installation and authorized repositories; the repositories already connected are checked in
 * advance.
 */
const props = defineProps<{ connector: Connector }>()
const emit = defineEmits<{ close: []; saved: [] }>()

const installations = ref<GitHubConnectorInstallation[]>([])
/** Repositories of each installation, by installation identifier. */
const repositoriesByInstallation = ref(new Map<number, GitHubConnectorRepository[]>())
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

const total = computed(() =>
  [...repositoriesByInstallation.value.values()].reduce((sum, list) => sum + list.length, 0),
)
/** The installations with their repositories that match the search; an empty one is hidden. */
const groups = computed(() => {
  const text = search.value.trim().toLowerCase()
  return installations.value
    .map((installation) => ({
      installation,
      repositories: (repositoriesByInstallation.value.get(installation.id) ?? []).filter((value) =>
        value.fullName.toLowerCase().includes(text),
      ),
    }))
    .filter((group) => group.repositories.length > 0)
})
/** Connected repositories that this save would remove. */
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

/** Every installation is read at once: the selection spans the personal account and the organizations. */
async function load() {
  loading.value = true
  error.value = ''
  try {
    installations.value = await api.githubConnectorInstallations(props.connector.id)
    const lists = await Promise.all(
      installations.value.map((installation) =>
        api.githubConnectorRepositories(props.connector.id, installation.id),
      ),
    )
    const byInstallation = new Map<number, GitHubConnectorRepository[]>()
    installations.value.forEach((installation, index) =>
      byInstallation.set(installation.id, lists[index]),
    )
    repositoriesByInstallation.value = byInstallation
    selected.value = new Set(
      lists
        .flat()
        .map((value) => value.fullName)
        .filter((name) => isConnected(name)),
    )
  } catch (cause) {
    error.value =
      cause instanceof Error ? cause.message : t('githubConnector.installationsUnavailable')
  } finally {
    loading.value = false
  }
}

async function save() {
  if (saving.value || selected.value.size === 0) return
  saving.value = true
  error.value = ''
  try {
    const choices = installations.value
      .map((installation) => ({
        installationId: installation.id,
        repositories: (repositoriesByInstallation.value.get(installation.id) ?? [])
          .map((value) => value.fullName)
          .filter((name) => selected.value.has(name)),
      }))
      .filter((choice) => choice.repositories.length > 0)
    await api.configureGitHubConnector(props.connector.id, {
      version: props.connector.version,
      installations: choices,
    })
    emit('saved')
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 409) {
      error.value = t('githubConnector.conflict')
    } else {
      error.value = cause instanceof Error ? cause.message : t('githubConnector.configureFailed')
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
    :title="t('githubConnector.selection')"
    :description="t('githubRepositories.pickerHint')"
    @close="emit('close')"
  >
    <form class="grid gap-4" @submit.prevent="save">
      <SkeletonRow v-if="loading" :count="4" />
      <template v-else-if="total">
        <Input
          v-if="total > 10"
          v-model="search"
          type="search"
          :placeholder="t('githubRepositories.searchOne')"
          :aria-label="t('githubRepositories.searchOne')"
        />
        <fieldset :disabled="saving">
          <legend class="ds-caption mb-1 text-fg-secondary">
            {{ t('githubRepositories.selectedCount', { selected: selected.size, total }) }}
          </legend>
          <div v-for="group in groups" :key="group.installation.id" class="mb-3">
            <p v-if="installations.length > 1" class="ds-caption mt-2 text-fg-secondary">
              {{ group.installation.login }}
            </p>
            <label
              v-for="repository in group.repositories"
              :key="repository.id"
              class="ds-body-sm flex min-h-9 cursor-pointer items-center gap-2 pointer-coarse:py-1"
            >
              <Checkbox
                :model-value="selected.has(repository.fullName)"
                :aria-label="repository.fullName"
                @update:model-value="toggle(repository.fullName, $event === true)"
              />
              <span class="min-w-0 break-words">{{ repository.fullName }}</span>
              <span v-if="repository.private" class="ds-caption text-fg-secondary">{{
                t('githubRepositories.private')
              }}</span>
            </label>
          </div>
          <p v-if="groups.length === 0" class="ds-body-sm text-fg-secondary">
            {{ t('githubRepositories.noneMatch') }}
          </p>
        </fieldset>
      </template>
      <p v-else-if="!error" class="ds-body-sm text-fg-secondary">
        {{ t('githubRepositories.noneAccessible') }}
      </p>

      <div
        class="sticky -bottom-4 -mx-4 -mb-4 grid gap-2 border-t bg-background p-4 sm:-bottom-5 sm:-mx-5 sm:-mb-5 sm:px-5"
      >
        <InlineAlert v-if="error" variant="error">{{ error }}</InlineAlert>
        <p v-else-if="!loading && removed.length" class="ds-body-sm text-fg-warning" role="status">
          {{
            t('githubRepositories.removedCount', {
              count: removed.length,
              names: removed.slice(0, 3).join(', ') + (removed.length > 3 ? '…' : ''),
            })
          }}
        </p>
        <div class="flex justify-end gap-2">
          <Button variant="ghost" @click="emit('close')">{{ t('common.cancel') }}</Button>
          <Button type="submit" :disabled="saving || loading || selected.size === 0">
            {{ saving ? t('common.saving') : t('githubConnector.saveRepositories') }}
          </Button>
        </div>
      </div>
    </form>
  </Modal>
</template>
