<script setup lang="ts">
import { computed, ref, watch } from 'vue'

import SelectField from '@/components/ds/SelectField.vue'
import StatusPill from '@/components/ds/StatusPill.vue'
import Button from '@/components/ui/Button.vue'
import Input from '@/components/ui/Input.vue'
import Modal from '@/components/ui/Modal.vue'
import { Checkbox } from '@/components/ui/checkbox'
import { ApiError, api } from '@/lib/api'
import { describeWorkflowRule } from '@/lib/githubRepositories'
import type {
  GitHubListChoice,
  GitHubListMapping,
  GitHubListMappings,
  GitHubWorkflowStatusRule,
} from '@/types/api'
import { t } from '@/i18n'

/** List and automations of a single repository: saving does not touch the other repositories. */
const props = defineProps<{
  connectorId: string
  version: number
  mapping: GitHubListMapping
  lists: GitHubListChoice[]
}>()
const emit = defineEmits<{
  close: []
  saved: [value: GitHubListMappings]
  'list-created': []
  reload: []
}>()

type Draft = {
  listId: string
  open: string
  closed: string
  rules: GitHubWorkflowStatusRule[]
}

const stored = (): Draft => ({
  listId: props.mapping.listId ?? '',
  open: props.mapping.openStatusId ?? '',
  closed: props.mapping.closedStatusId ?? '',
  rules: props.mapping.workflowRules.map((rule) => ({
    ...rule,
    // A rule saved by an older version can carry null instead of an empty list.
    workflowIds: [...(rule.workflowIds ?? [])],
    sourceStatusIds: [...(rule.sourceStatusIds ?? [])],
  })),
})

const draft = ref<Draft>(stored())
const saving = ref(false)
const error = ref('')
const creating = ref(false)
const newListName = ref('')
let created = false

const repository = computed(() => props.mapping.repository)
const list = computed(() => props.lists.find((entry) => entry.id === draft.value.listId))
const dirty = computed(() => JSON.stringify(draft.value) !== JSON.stringify(stored()))
const listChanged = computed(() => draft.value.listId !== (props.mapping.listId ?? ''))
const activeWorkflows = computed(() =>
  props.mapping.workflows.filter((workflow) => workflow.state === 'active'),
)
const listOptions = computed(() => [
  { value: '', label: t('githubRepositories.noList') },
  ...props.lists.map((entry) => ({ value: entry.id, label: entry.name })),
])
const statusOptions = computed(() =>
  (list.value?.statuses ?? []).map((status) => ({ value: status.id, label: status.name })),
)

// A list created from the panel is already linked by the server: the draft starts again from it.
watch(
  () => props.mapping.listId,
  () => {
    if (!created) return
    created = false
    draft.value = stored()
  },
)

function defaultStatuses(value: GitHubListChoice | undefined) {
  const statuses = value?.statuses ?? []
  const open = statuses.find((status) => status.group === 'active') ?? statuses[0]
  const closed =
    statuses.find((status) => status.group === 'done') ??
    statuses.find((status) => status.group === 'closed') ??
    statuses.at(-1)
  return { open: open?.id ?? '', closed: closed?.id ?? '' }
}

/** Going back to the saved list restores its statuses and its rules. */
function changeList(listId: string) {
  draft.value =
    listId === (props.mapping.listId ?? '')
      ? stored()
      : { listId, ...defaultStatuses(props.lists.find((entry) => entry.id === listId)), rules: [] }
}

function addRule() {
  const statuses = list.value?.statuses ?? []
  const targetStatusId = list.value?.pullRequestClosingStatusId ?? ''
  const targetIndex = statuses.findIndex((status) => status.id === targetStatusId)
  draft.value.rules.push({
    workflowIds: [],
    branch: '',
    sourceStatusIds: statuses
      .slice(0, Math.max(targetIndex, 0))
      .filter((status) => status.group === 'active')
      .map((status) => status.id),
    targetStatusId,
  })
}

/**
 * Choices on offer, plus those already saved that no longer exist: this way they can be removed.
 */
function workflowChoices(rule: GitHubWorkflowStatusRule) {
  const missing = rule.workflowIds.filter(
    (id) => !activeWorkflows.value.some((workflow) => workflow.id === id),
  )
  return [
    ...activeWorkflows.value.map(({ id, name }) => ({ id, name })),
    ...missing.map((id) => {
      const known = props.mapping.workflows.find((workflow) => workflow.id === id)
      return {
        id,
        name: known
          ? t('runs.workflowDisabled', { name: known.name })
          : t('githubRepositories.deletedWorkflowId', { id }),
      }
    }),
  ]
}

function sourceChoices(rule: GitHubWorkflowStatusRule) {
  const statuses = list.value?.statuses ?? []
  return [
    ...statuses.map(({ id, name }) => ({ id, name })),
    ...rule.sourceStatusIds
      .filter((id) => !statuses.some((status) => status.id === id))
      .map((id) => ({ id, name: t('githubRepositories.deletedStatusOption') })),
  ]
}

/** The merge replaces the workflows: a rule has one trigger. The field disappears when it is unchecked. */
function setMergeTrigger(rule: GitHubWorkflowStatusRule, merge: boolean) {
  if (merge) {
    rule.onMerge = true
    rule.workflowIds = []
  } else delete rule.onMerge
}

/** The field disappears on resume: the rule becomes identical to the saved one again. */
function togglePause(rule: GitHubWorkflowStatusRule) {
  if (rule.paused) delete rule.paused
  else rule.paused = true
}

function toggled<T>(values: T[], value: T, checked: boolean): T[] {
  return checked ? [...new Set([...values, value])] : values.filter((entry) => entry !== value)
}

function fail(cause: unknown, fallback: string) {
  if (cause instanceof ApiError && cause.status === 409) {
    error.value = t('githubRepositories.conflict')
    emit('reload')
    return
  }
  error.value = cause instanceof Error ? cause.message : fallback
}

async function save() {
  if (saving.value) return
  saving.value = true
  error.value = ''
  const { listId, open, closed, rules } = draft.value
  try {
    emit(
      'saved',
      await api.saveGitHubConnectorListMappings(props.connectorId, {
        version: props.version,
        repository: repository.value,
        mappings: { [repository.value]: listId },
        statusMappings: listId ? { [repository.value]: { open, closed } } : {},
        workflowRules: listId ? { [repository.value]: rules } : {},
      }),
    )
  } catch (cause) {
    fail(cause, t('githubMapping.saveFailed'))
  } finally {
    saving.value = false
  }
}

function beginCreate() {
  creating.value = true
  newListName.value = repository.value.split('/')[1] ?? repository.value
}

async function createList() {
  if (saving.value) return
  const name = newListName.value.trim()
  if (!name) {
    error.value = t('githubMapping.listNameRequired')
    return
  }
  saving.value = true
  error.value = ''
  try {
    await api.createGitHubMappedList(props.connectorId, {
      version: props.version,
      repository: repository.value,
      name,
    })
    creating.value = false
    created = true
    emit('list-created')
  } catch (cause) {
    fail(cause, t('githubMapping.listCreateFailed'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <Modal
    open
    placement="right"
    :title="repository"
    :description="t('githubRepositories.editorHint')"
    :persistent="dirty"
    @close="emit('close')"
  >
    <form class="grid gap-6" @submit.prevent="save">
      <section class="grid gap-2">
        <h3 class="ds-body-sm-strong">{{ t('githubRepositories.linkedList') }}</h3>
        <div class="flex flex-wrap gap-2">
          <SelectField
            :model-value="draft.listId"
            :options="listOptions"
            :disabled="saving"
            :placeholder="t('githubRepositories.listUnavailable')"
            class="min-w-0 flex-1 basis-56"
            :aria-label="t('githubMapping.listFor', { repository })"
            @update:model-value="changeList"
          />
          <Button v-if="!creating" variant="outline" :disabled="saving" @click="beginCreate">
            {{ t('githubMapping.createList') }}
          </Button>
        </div>
        <div v-if="creating" class="flex flex-wrap gap-2">
          <Input
            v-model="newListName"
            class="min-w-0 flex-1 basis-56"
            :aria-label="t('githubMapping.newListFor', { repository })"
            :placeholder="t('githubMapping.newListName')"
            @keydown.enter.prevent="createList"
          />
          <Button :disabled="saving" @click="createList">
            {{ saving ? t('common.creating') : t('githubRepositories.createAndLink') }}
          </Button>
          <Button variant="ghost" @click="creating = false">{{ t('common.cancel') }}</Button>
        </div>
        <p
          v-if="mapping.listId && (listChanged || creating)"
          class="ds-body-sm text-fg-warning"
          role="status"
        >
          {{
            draft.listId || creating
              ? t('githubRepositories.otherListHint')
              : t('githubRepositories.noListHint')
          }}
        </p>
        <p v-else-if="!draft.listId" class="ds-body-sm text-fg-secondary">
          {{ t('githubRepositories.chooseListHint') }}
        </p>
      </section>

      <template v-if="list">
        <section class="grid gap-2">
          <h3 class="ds-body-sm-strong">Issues</h3>
          <div class="grid gap-3 sm:grid-cols-2">
            <div class="ds-body-sm grid gap-1">
              {{ t('githubRepositories.issueOpen') }}
              <SelectField
                v-model="draft.open"
                :options="statusOptions"
                :disabled="saving"
                :placeholder="t('githubMapping.chooseStatus')"
                :aria-label="t('githubRepositories.openStatusFor', { repository })"
              />
            </div>
            <div class="ds-body-sm grid gap-1">
              {{ t('githubRepositories.issueClosed') }}
              <SelectField
                v-model="draft.closed"
                :options="statusOptions"
                :disabled="saving"
                :placeholder="t('githubMapping.chooseStatus')"
                :aria-label="t('githubRepositories.closedStatusFor', { repository })"
              />
            </div>
          </div>
        </section>

        <section class="grid gap-3">
          <div>
            <h3 class="ds-body-sm-strong">{{ t('githubRepositories.afterWorkflow') }}</h3>
            <p class="ds-body-sm text-fg-secondary">
              {{ t('githubRepositories.rulesHint') }}
            </p>
          </div>
          <fieldset
            v-for="(rule, index) in draft.rules"
            :key="index"
            class="grid min-w-0 gap-4 rounded-lg border border-line-subtle p-3"
            :disabled="saving"
          >
            <legend class="sr-only">{{ t('githubMapping.rule', { number: index + 1 }) }}</legend>
            <div class="grid gap-2">
              <div class="flex flex-wrap items-center justify-end gap-1">
                <StatusPill
                  v-if="rule.paused"
                  class="mr-auto"
                  :label="t('recurrence.state.paused')"
                  kind="later"
                  tone="slate"
                />
                <Button
                  size="sm"
                  variant="ghost"
                  :aria-label="
                    rule.paused
                      ? t('githubRepositories.resumeRule', { number: index + 1, repository })
                      : t('githubRepositories.pauseRule', { number: index + 1, repository })
                  "
                  @click="togglePause(rule)"
                >
                  {{ rule.paused ? t('recurrence.resume') : t('recurrence.pause') }}
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  :aria-label="t('githubMapping.deleteRule', { number: index + 1, repository })"
                  @click="draft.rules.splice(index, 1)"
                >
                  {{ t('common.delete') }}
                </Button>
              </div>
              <p class="ds-body-sm min-w-0 break-words">
                {{ describeWorkflowRule(rule, list, mapping.workflows) }}
              </p>
              <p v-if="rule.paused" class="ds-caption text-fg-secondary">
                {{ t('githubRepositories.ruleReplacesCloses') }}
              </p>
            </div>
            <div
              role="group"
              :aria-label="t('githubRepositories.workflowsOfRule', { number: index + 1 })"
            >
              <p class="ds-caption text-fg-secondary">{{ t('githubRepositories.workflows') }}</p>
              <div class="flex flex-wrap gap-x-5 pointer-coarse:mt-1 pointer-coarse:gap-y-2">
                <label class="ds-body-sm flex min-h-9 items-center gap-2">
                  <Checkbox
                    :model-value="rule.onMerge === true"
                    :disabled="saving"
                    :aria-label="t('githubRepositories.mergeTrigger')"
                    @update:model-value="setMergeTrigger(rule, $event === true)"
                  />
                  <span class="min-w-0 break-words">{{
                    t('githubRepositories.mergeTrigger')
                  }}</span>
                </label>
                <label
                  v-for="workflow in workflowChoices(rule)"
                  :key="workflow.id"
                  class="ds-body-sm flex min-h-9 items-center gap-2"
                >
                  <Checkbox
                    :model-value="rule.workflowIds.includes(workflow.id)"
                    :disabled="saving || rule.onMerge === true"
                    :aria-label="workflow.name"
                    @update:model-value="
                      rule.workflowIds = toggled(rule.workflowIds, workflow.id, $event === true)
                    "
                  />
                  <span class="min-w-0 break-words">{{ workflow.name }}</span>
                </label>
              </div>
            </div>
            <label class="ds-caption grid gap-1 text-fg-secondary">
              {{ rule.onMerge ? t('githubMapping.targetBranch') : t('githubMapping.branch') }}
              <Input v-model="rule.branch" class="text-foreground" placeholder="main" />
            </label>
            <div
              role="group"
              :aria-label="t('githubRepositories.sourcesOfRule', { number: index + 1 })"
            >
              <p class="ds-caption text-fg-secondary">{{ t('githubRepositories.sources') }}</p>
              <div class="flex flex-wrap gap-x-5 pointer-coarse:mt-1 pointer-coarse:gap-y-2">
                <label
                  v-for="status in sourceChoices(rule)"
                  :key="status.id"
                  class="ds-body-sm flex min-h-9 items-center gap-2"
                >
                  <Checkbox
                    :model-value="rule.sourceStatusIds.includes(status.id)"
                    :disabled="saving"
                    :aria-label="status.name"
                    @update:model-value="
                      rule.sourceStatusIds = toggled(
                        rule.sourceStatusIds,
                        status.id,
                        $event === true,
                      )
                    "
                  />
                  <span class="min-w-0 break-words">{{ status.name }}</span>
                </label>
              </div>
            </div>
            <div class="ds-caption grid gap-1 text-fg-secondary">
              {{ t('githubRepositories.target') }}
              <SelectField
                v-model="rule.targetStatusId"
                :options="statusOptions"
                :disabled="saving"
                :placeholder="t('githubMapping.chooseStatus')"
                class="text-foreground"
                :aria-label="t('githubMapping.targetStatusFor', { number: index + 1, repository })"
              />
            </div>
          </fieldset>
          <Button
            v-if="activeWorkflows.length"
            variant="outline"
            size="sm"
            class="justify-self-start"
            :disabled="saving"
            @click="addRule"
          >
            {{ t('githubMapping.addRule') }}
          </Button>
          <p v-else class="ds-body-sm text-fg-secondary">
            {{ t('githubRepositories.noWorkflow') }}
          </p>
        </section>
      </template>

      <div
        class="sticky -bottom-4 -mx-4 -mb-4 grid gap-2 border-t bg-background p-4 sm:-bottom-5 sm:-mx-5 sm:-mb-5 sm:px-5"
      >
        <p v-if="error" class="ds-body-sm text-fg-danger" role="alert">{{ error }}</p>
        <div class="flex justify-end gap-2">
          <Button variant="ghost" @click="emit('close')">{{ t('common.cancel') }}</Button>
          <Button type="submit" :disabled="saving || !dirty">
            {{ saving ? t('common.saving') : t('common.save') }}
          </Button>
        </div>
      </div>
    </form>
  </Modal>
</template>
