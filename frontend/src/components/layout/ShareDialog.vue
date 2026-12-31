<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import SelectField from '@/components/ds/SelectField.vue'
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar'
import Button from '@/components/ui/Button.vue'
import Modal from '@/components/ui/Modal.vue'
import { useHouseholdMembers } from '@/composables/useHouseholdMembers'
import { useShareDialog } from '@/composables/useShareDialog'
import {
  PERMISSION_OPTIONS,
  permissionLabel,
  shareScopeText,
  shareableMembers,
  sortGrants,
} from '@/lib/access'
import { api, ApiError } from '@/lib/api'
import { initials } from '@/lib/people'
import type { AccessGrant, AccessPermission } from '@/types/api'
import { t } from '@/i18n'
import { MessageText } from '@/i18n/MessageText'

/** “Share…”: gives a member a right that goes down the tree. */
const dialog = useShareDialog()
const household = useHouseholdMembers()

const grants = ref<AccessGrant[]>([])
const loading = ref(false)
const busy = ref(false)
const error = ref('')
const memberId = ref('')
const permission = ref<AccessPermission>('read')

const target = computed(() => dialog.target.value)
const candidates = computed(() => shareableMembers(household.members.value))
const memberOptions = computed(() =>
  candidates.value.map((member) => ({
    value: member.id,
    label:
      member.role === 'reader' ? t('share.readOnlyMember', { name: member.name }) : member.name,
  })),
)
const selected = computed(() => candidates.value.find((member) => member.id === memberId.value))
const permissionOptions = computed(() =>
  selected.value?.role === 'reader'
    ? PERMISSION_OPTIONS.filter((option) => option.value === 'read')
    : PERMISSION_OPTIONS,
)
const memberOf = (id: string) => household.members.value.find((member) => member.id === id)
const rows = computed(() => sortGrants(grants.value))

const message = (cause: unknown) =>
  cause instanceof ApiError || cause instanceof Error ? cause.message : t('common.actionFailed')

async function load() {
  const current = target.value
  if (!current) return
  loading.value = true
  error.value = ''
  try {
    const [values] = await Promise.all([
      api.accessGrants({ level: current.level, resourceId: current.id }),
      household.load(),
    ])
    grants.value = values
  } catch (cause) {
    error.value = message(cause)
  } finally {
    loading.value = false
  }
}

watch(
  target,
  (value) => {
    grants.value = []
    memberId.value = ''
    permission.value = 'read'
    if (value) void load()
  },
  { immediate: true },
)
watch(selected, (member) => {
  if (member?.role === 'reader') permission.value = 'read'
})

async function run(action: () => Promise<unknown>) {
  busy.value = true
  error.value = ''
  try {
    await action()
    await load()
  } catch (cause) {
    error.value = message(cause)
  } finally {
    busy.value = false
  }
}

const share = () =>
  run(async () => {
    const current = target.value
    if (!current || !memberId.value) return
    await api.shareAccess({
      memberId: memberId.value,
      level: current.level,
      resourceId: current.id,
      permission: permission.value,
    })
    memberId.value = ''
  })

const change = (grant: AccessGrant, value: AccessPermission) =>
  run(() => api.updateAccessGrant(grant.id, value, grant.version))

const revoke = (grant: AccessGrant) => run(() => api.revokeAccessGrant(grant.id, grant.version))
</script>

<template>
  <Modal
    :open="Boolean(target)"
    :title="target ? t('topbar.shareNamed', { name: target.name }) : t('common.share')"
    :description="target ? shareScopeText(target.level) : ''"
    @close="dialog.close()"
  >
    <div v-if="target" class="space-y-4" data-testid="share-dialog">
      <form v-if="candidates.length" class="flex flex-wrap items-end gap-2" @submit.prevent="share">
        <div class="min-w-40 flex-1 space-y-1.5">
          <label for="share-member" class="ds-body-sm font-medium">{{ t('common.member') }}</label>
          <SelectField
            id="share-member"
            :model-value="memberId"
            :options="memberOptions"
            :placeholder="t('share.chooseMember')"
            :aria-label="t('common.member')"
            @update:model-value="memberId = String($event)"
          />
        </div>
        <div class="w-40 space-y-1.5">
          <label for="share-permission" class="ds-body-sm font-medium">{{
            t('share.permission')
          }}</label>
          <SelectField
            id="share-permission"
            :model-value="permission"
            :options="permissionOptions"
            :aria-label="t('share.permission')"
            @update:model-value="permission = $event as AccessPermission"
          />
        </div>
        <Button type="submit" :disabled="busy || !memberId">{{ t('common.share') }}</Button>
      </form>
      <p v-else-if="!household.loading.value" class="ds-body-sm text-fg-secondary">
        <MessageText message="share.noCandidate">
          <template #link>
            <RouterLink to="/settings/members" class="underline" @click="dialog.close()">{{
              t('share.membersLink')
            }}</RouterLink>
          </template>
        </MessageText>
      </p>

      <InlineAlert v-if="error" variant="error">{{ error }}</InlineAlert>

      <section class="space-y-2">
        <h3 class="ds-body-sm-strong">{{ t('share.whoHasAccess') }}</h3>
        <p v-if="loading" class="ds-caption text-fg-secondary">{{ t('common.loading') }}</p>
        <p v-else-if="!rows.length" class="ds-caption text-fg-secondary">
          {{ t('share.adminsOnly') }}
        </p>
        <ul v-else class="divide-y divide-line-subtle rounded-lg border border-line-subtle">
          <li
            v-for="grant in rows"
            :key="grant.id"
            class="flex flex-wrap items-center gap-3 p-2.5"
            data-testid="share-grant"
          >
            <Avatar class="size-8 shrink-0">
              <AvatarImage
                v-if="memberOf(grant.memberId)?.picture"
                :src="memberOf(grant.memberId)!.picture!"
                alt=""
                referrerpolicy="no-referrer"
              />
              <AvatarFallback class="ds-caption bg-tag-brand text-tag-brand-fg">{{
                initials(memberOf(grant.memberId)?.name ?? '?')
              }}</AvatarFallback>
            </Avatar>
            <div class="min-w-0 flex-1">
              <p class="ds-body-sm truncate font-medium">
                {{ memberOf(grant.memberId)?.name ?? t('share.removedMember') }}
              </p>
              <p v-if="grant.inherited" class="ds-caption truncate text-fg-secondary">
                {{
                  t('share.inherited', {
                    permission: permissionLabel(grant.permission),
                    source: grant.sourceName,
                  })
                }}
              </p>
            </div>
            <template v-if="!grant.inherited">
              <SelectField
                class="w-36"
                :model-value="grant.permission"
                :options="
                  memberOf(grant.memberId)?.role === 'reader'
                    ? PERMISSION_OPTIONS.filter((option) => option.value === 'read')
                    : PERMISSION_OPTIONS
                "
                :aria-label="
                  t('share.permissionOf', {
                    name: memberOf(grant.memberId)?.name ?? t('share.thisMember'),
                  })
                "
                @update:model-value="change(grant, $event as AccessPermission)"
              />
              <Button variant="outline" size="sm" :disabled="busy" @click="revoke(grant)">{{
                t('common.remove')
              }}</Button>
            </template>
          </li>
        </ul>
      </section>
    </div>
  </Modal>
</template>
