<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'

import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import Input from '@/components/ui/Input.vue'
import SelectField from '@/components/ds/SelectField.vue'
import { ApiError, api } from '@/lib/api'
import { describeGitHubSync, waitGitHubSync } from '@/lib/githubSync'
import type { Connector, GitHubListMappings, GitHubWorkflowStatusRule } from '@/types/api'

const props = defineProps<{ connector: Connector }>()
const emit = defineEmits<{ updated: [] }>()

const state = ref<GitHubListMappings | null>(null)
const loading = ref(true)
const saving = ref(false)
const error = ref('')
const mappings = reactive<Record<string, string>>({})
const statusMappings = reactive<Record<string, { open: string; closed: string }>>({})
const workflowRules = reactive<Record<string, GitHubWorkflowStatusRule[]>>({})
const creatingRepository = ref('')
const creatingName = ref('')
const syncingRepository = ref('')
const syncMessage = ref('')

function apply(value: GitHubListMappings) {
  state.value = value
  for (const repository of value.mappings) {
    mappings[repository.repository] = repository.listId ?? ''
    statusMappings[repository.repository] = {
      open: repository.openStatusId ?? '',
      closed: repository.closedStatusId ?? '',
    }
    workflowRules[repository.repository] = repository.workflowRules.map((rule) => ({
      ...rule,
      workflowIds: [...rule.workflowIds],
      sourceStatusIds: [...rule.sourceStatusIds],
    }))
  }
}

function defaultStatuses(listID: string) {
  const statuses = state.value?.lists.find((list) => list.id === listID)?.statuses ?? []
  const open = statuses.find((status) => status.group === 'active') ?? statuses[0]
  const closed =
    statuses.find((status) => status.group === 'done') ??
    statuses.find((status) => status.group === 'closed') ??
    statuses.at(-1)
  return { open: open?.id ?? '', closed: closed?.id ?? '' }
}

function changeList(repository: string, listID: string) {
  mappings[repository] = listID
  if (listID) {
    statusMappings[repository] = defaultStatuses(listID)
    workflowRules[repository] = []
  }
}

const listOptions = computed(() => [
  { value: '', label: 'Ne pas synchroniser' },
  ...(state.value?.lists ?? []).map((list) => ({ value: list.id, label: list.name })),
])

function statusOptions(listID: string) {
  return (state.value?.lists.find((list) => list.id === listID)?.statuses ?? []).map((status) => ({
    value: status.id,
    label: status.name,
  }))
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    apply(await api.githubConnectorListMappings(props.connector.id))
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'Chargement du mapping impossible.'
  } finally {
    loading.value = false
  }
}

async function save() {
  if (!state.value || saving.value) return
  saving.value = true
  error.value = ''
  try {
    apply(
      await api.saveGitHubConnectorListMappings(props.connector.id, {
        version: state.value.version,
        mappings: { ...mappings },
        statusMappings: Object.fromEntries(
          Object.entries(mappings)
            .filter(([, listID]) => listID)
            .map(([repository]) => [
              repository,
              statusMappings[repository] ?? { open: '', closed: '' },
            ]),
        ),
        workflowRules: Object.fromEntries(
          Object.entries(mappings)
            .filter(([, listID]) => listID)
            .map(([repository]) => [repository, workflowRules[repository] ?? []]),
        ),
      }),
    )
    emit('updated')
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 409) {
      error.value = 'Le connecteur a changé. Rechargez le mapping avant de réessayer.'
    } else {
      error.value = cause instanceof Error ? cause.message : 'Enregistrement impossible.'
    }
  } finally {
    saving.value = false
  }
}

function addWorkflowRule(repository: string) {
  workflowRules[repository] ??= []
  const list = state.value?.lists.find((entry) => entry.id === mappings[repository])
  const legacyTargetId = list?.pullRequestClosingStatusId ?? ''
  const targetIndex = list?.statuses.findIndex((status) => status.id === legacyTargetId) ?? -1
  const sourceStatusIds =
    targetIndex > 0
      ? list!.statuses
          .slice(0, targetIndex)
          .filter((status) => status.group === 'active')
          .map((status) => status.id)
      : []
  workflowRules[repository]!.push({
    workflowIds: [],
    branch: '',
    sourceStatusIds,
    targetStatusId: legacyTargetId,
  })
}

function removeWorkflowRule(repository: string, index: number) {
  workflowRules[repository]?.splice(index, 1)
}

function toggleRuleWorkflow(rule: GitHubWorkflowStatusRule, workflowId: number, checked: boolean) {
  rule.workflowIds = checked
    ? [...new Set([...rule.workflowIds, workflowId])]
    : rule.workflowIds.filter((id) => id !== workflowId)
}

function toggleRuleSourceStatus(
  rule: GitHubWorkflowStatusRule,
  statusId: string,
  checked: boolean,
) {
  rule.sourceStatusIds = checked
    ? [...new Set([...rule.sourceStatusIds, statusId])]
    : rule.sourceStatusIds.filter((id) => id !== statusId)
}

async function createList(repository: string) {
  if (!state.value || saving.value) return
  const name = creatingName.value.trim()
  if (!name) {
    error.value = 'Donnez un nom à la nouvelle liste.'
    return
  }

  saving.value = true
  error.value = ''
  try {
    const result = await api.createGitHubMappedList(props.connector.id, {
      version: state.value.version,
      repository,
      name,
    })
    mappings[repository] = result.list.id
    creatingRepository.value = ''
    creatingName.value = ''
    await load()
    emit('updated')
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 409) {
      error.value = 'Le connecteur a changé. Rechargez le mapping avant de réessayer.'
    } else {
      error.value = cause instanceof Error ? cause.message : 'Création de la liste impossible.'
    }
  } finally {
    saving.value = false
  }
}

function beginCreate(repository: string) {
  creatingRepository.value = repository
  creatingName.value = repository.split('/')[1] ?? repository
  error.value = ''
}

async function syncIssues(repository: string) {
  if (saving.value) return
  syncingRepository.value = repository
  syncMessage.value = ''
  error.value = ''
  try {
    syncMessage.value = 'Synchronisation des Issues lancée…'
    const started = await api.syncGitHubIssues(props.connector.id, repository)
    syncMessage.value = describeGitHubSync(await waitGitHubSync(props.connector.id, started))
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'Synchronisation impossible.'
  } finally {
    syncingRepository.value = ''
  }
}

watch(() => props.connector.version, load)
onMounted(load)
</script>

<template>
  <Card class="grid gap-3 border-dashed p-4">
    <div>
      <h3 class="font-semibold">Mapping des dépôts vers les listes</h3>
      <p class="text-sm text-muted-foreground">
        Choisissez où créer les cartes issues de chaque dépôt. Un dépôt sans liste reste désactivé.
      </p>
    </div>
    <div v-if="loading" class="text-sm text-muted-foreground" role="status">
      Chargement du mapping…
    </div>
    <div v-else-if="state" class="grid gap-2">
      <div
        v-for="mapping in state.mappings"
        :key="mapping.repository"
        class="grid gap-2 rounded-lg border p-3 sm:grid-cols-[minmax(0,1fr)_minmax(12rem,1fr)_auto]"
      >
        <div class="min-w-0 self-center">
          <p class="truncate text-sm font-medium" :title="mapping.repository">
            {{ mapping.repository }}
          </p>
          <p class="text-xs text-muted-foreground">
            {{ mapping.listName || 'Aucune synchronisation' }}
          </p>
        </div>
        <SelectField
          :model-value="mappings[mapping.repository] ?? ''"
          :options="listOptions"
          :disabled="saving"
          class="self-center"
          :aria-label="`Liste Girdra pour ${mapping.repository}`"
          @update:model-value="changeList(mapping.repository, $event)"
        />
        <Button
          type="button"
          size="sm"
          variant="outline"
          :disabled="saving"
          @click="beginCreate(mapping.repository)"
        >
          Créer une liste
        </Button>
        <div v-if="mappings[mapping.repository]" class="grid gap-2 sm:col-span-3 sm:grid-cols-2">
          <div class="grid gap-1 text-sm">
            Statut Girdra lorsque l’Issue est ouverte
            <SelectField
              v-model="statusMappings[mapping.repository]!.open"
              :options="statusOptions(mappings[mapping.repository] ?? '')"
              :disabled="saving"
              placeholder="Choisir un statut"
              :aria-label="`Statut Girdra lorsque l’Issue est ouverte pour ${mapping.repository}`"
            />
          </div>
          <div class="grid gap-1 text-sm">
            Statut Girdra lorsque l’Issue est fermée
            <SelectField
              v-model="statusMappings[mapping.repository]!.closed"
              :options="statusOptions(mappings[mapping.repository] ?? '')"
              :disabled="saving"
              placeholder="Choisir un statut"
              :aria-label="`Statut Girdra lorsque l’Issue est fermée pour ${mapping.repository}`"
            />
          </div>
        </div>
        <section
          v-if="mappings[mapping.repository]"
          class="grid gap-3 border-t pt-3 sm:col-span-3"
          :aria-label="`Règles de transition GitHub Actions pour ${mapping.repository}`"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h4 class="text-sm font-semibold">Transitions après succès d’un workflow</h4>
              <p class="text-xs text-muted-foreground">
                Les règles configurées prennent la main sur le fallback « Closes » de la liste. Sans
                règle, seul le premier « Closes HS-XXX » peut appliquer le statut de clôture. «
                Fixes », « Resolves » et « Girdra-Items » restent des liens.
              </p>
            </div>
            <Button
              type="button"
              size="sm"
              variant="outline"
              :disabled="
                saving || !mapping.workflows.some((workflow) => workflow.state === 'active')
              "
              @click="addWorkflowRule(mapping.repository)"
            >
              Ajouter une règle
            </Button>
          </div>
          <p
            v-if="
              state?.lists.find((list) => list.id === mappings[mapping.repository])
                ?.pullRequestClosingStatusId && !(workflowRules[mapping.repository]?.length ?? 0)
            "
            class="text-xs text-muted-foreground"
            role="status"
          >
            Un ancien statut après fusion est enregistré pour cette liste. « Ajouter une règle »
            propose ce statut et les statuts actifs précédents ; sélectionnez les workflows avant
            d’enregistrer.
          </p>
          <div
            v-for="(rule, ruleIndex) in workflowRules[mapping.repository] ?? []"
            :key="`${mapping.repository}-${ruleIndex}`"
            class="grid gap-3 rounded-md border p-3"
          >
            <div class="flex items-start justify-between gap-2">
              <p class="text-sm font-medium">Règle {{ ruleIndex + 1 }}</p>
              <Button
                type="button"
                size="sm"
                variant="ghost"
                :disabled="saving"
                :aria-label="`Supprimer la règle ${ruleIndex + 1} pour ${mapping.repository}`"
                @click="removeWorkflowRule(mapping.repository, ruleIndex)"
              >
                Supprimer
              </Button>
            </div>
            <fieldset class="grid gap-2">
              <legend class="text-sm">
                Workflow(s) requis — tous doivent réussir sur le même commit
              </legend>
              <label
                v-for="workflow in mapping.workflows.filter((entry) => entry.state === 'active')"
                :key="workflow.id"
                class="flex min-h-10 items-center gap-2 text-sm"
              >
                <input
                  type="checkbox"
                  :checked="rule.workflowIds.includes(workflow.id)"
                  :disabled="saving"
                  @change="
                    toggleRuleWorkflow(
                      rule,
                      workflow.id,
                      ($event.target as HTMLInputElement).checked,
                    )
                  "
                />
                <span>{{ workflow.name }}</span>
              </label>
              <p
                v-if="!mapping.workflows.some((workflow) => workflow.state === 'active')"
                class="text-xs text-muted-foreground"
              >
                Aucun workflow actif synchronisé pour ce dépôt.
              </p>
            </fieldset>
            <label class="grid gap-1 text-sm">
              Branche (facultative)
              <Input v-model="rule.branch" :disabled="saving" placeholder="main" />
            </label>
            <fieldset class="grid gap-2">
              <legend class="text-sm">Statuts sources</legend>
              <label
                v-for="status in state?.lists.find(
                  (list) => list.id === mappings[mapping.repository],
                )?.statuses ?? []"
                :key="status.id"
                class="flex min-h-10 items-center gap-2 text-sm"
              >
                <input
                  type="checkbox"
                  :checked="rule.sourceStatusIds.includes(status.id)"
                  :disabled="saving"
                  @change="
                    toggleRuleSourceStatus(
                      rule,
                      status.id,
                      ($event.target as HTMLInputElement).checked,
                    )
                  "
                />
                <span>{{ status.name }}</span>
              </label>
            </fieldset>
            <div class="grid gap-1 text-sm">
              Statut cible
              <SelectField
                v-model="rule.targetStatusId"
                :options="statusOptions(mappings[mapping.repository] ?? '')"
                :disabled="saving"
                placeholder="Choisir un statut"
                :aria-label="`Statut cible de la règle ${ruleIndex + 1} pour ${mapping.repository}`"
              />
            </div>
          </div>
        </section>
        <p
          v-if="mapping.statusMappingError"
          class="text-sm text-fg-danger sm:col-span-3"
          role="alert"
        >
          Le mapping GitHub de cette liste doit être vérifié : {{ mapping.statusMappingError }}
        </p>
        <p
          v-if="mapping.workflowRuleError"
          class="text-sm text-fg-danger sm:col-span-3"
          role="alert"
        >
          Les règles GitHub Actions de ce dépôt doivent être vérifiées :
          {{ mapping.workflowRuleError }}
        </p>
        <Button
          v-if="mappings[mapping.repository]"
          type="button"
          size="sm"
          variant="ghost"
          :disabled="saving || syncingRepository !== ''"
          @click="syncIssues(mapping.repository)"
        >
          {{ syncingRepository === mapping.repository ? 'Synchronisation…' : 'Synchroniser' }}
        </Button>
        <div
          v-if="creatingRepository === mapping.repository"
          class="grid gap-2 sm:col-span-3 sm:grid-cols-[minmax(0,1fr)_auto_auto]"
        >
          <Input
            v-model="creatingName"
            :aria-label="`Nom de la liste pour ${mapping.repository}`"
            placeholder="Nom de la nouvelle liste"
            @keyup.enter="createList(mapping.repository)"
          />
          <Button
            type="button"
            size="sm"
            :disabled="saving"
            @click="createList(mapping.repository)"
          >
            {{ saving ? 'Création…' : 'Créer et lier' }}
          </Button>
          <Button type="button" size="sm" variant="ghost" @click="creatingRepository = ''">
            Annuler
          </Button>
        </div>
      </div>
    </div>
    <p v-else class="text-sm text-muted-foreground">Aucun dépôt autorisé à mapper.</p>
    <p v-if="syncMessage" class="text-sm text-fg-success" role="status">{{ syncMessage }}</p>
    <p v-if="error" class="text-sm text-fg-danger" role="alert">{{ error }}</p>
    <div v-if="state" class="flex justify-end">
      <Button type="button" :disabled="saving || loading" @click="save">
        {{ saving ? 'Enregistrement…' : 'Enregistrer le mapping' }}
      </Button>
    </div>
  </Card>
</template>
