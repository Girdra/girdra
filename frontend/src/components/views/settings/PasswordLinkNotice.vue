<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Check, Copy } from '@/components/icons'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import Button from '@/components/ui/Button.vue'
import { dateTime } from '@/lib/utils'
import type { HouseholdInviteResult } from '@/types/api'
import { t } from '@/i18n'
import { serverMessage } from '@/lib/api/messages'

/** Personal link that the owner passes on, when no email was sent. */
const props = defineProps<{ result: HouseholdInviteResult }>()
const emit = defineEmits<{ dismiss: [] }>()

const copied = ref(false)
const copyFailed = ref(false)
const active = computed(() => props.result.member.status === 'active')
const mailDetail = computed(() => serverMessage(props.result.mailError, props.result.mailDetail))

watch(
  () => props.result.link,
  () => {
    copied.value = false
    copyFailed.value = false
  },
)

async function copy() {
  copyFailed.value = false
  try {
    await navigator.clipboard.writeText(props.result.link)
    copied.value = true
  } catch {
    copyFailed.value = true
  }
}
</script>

<template>
  <InlineAlert
    variant="warning"
    :title="active ? t('passwordLink.passwordTitle') : t('passwordLink.invitationTitle')"
    dismissible
    data-testid="password-link"
    @dismiss="emit('dismiss')"
  >
    <p>
      {{ t('passwordLink.hint', { detail: mailDetail, email: result.member.email }) }}
      <template v-if="result.linkExpiresAt">
        {{ t('passwordLink.expiry', { date: dateTime(result.linkExpiresAt) }) }}
      </template>
    </p>
    <code class="mt-2 block break-all select-all">{{ result.link }}</code>
    <p v-if="copyFailed" role="alert" class="mt-2">
      {{ t('passwordLink.copyFailed') }}
    </p>
    <Button type="button" variant="outline" size="sm" class="mt-3" @click="copy">
      <component :is="copied ? Check : Copy" class="size-4" aria-hidden="true" />
      <span aria-live="polite">{{
        copied ? t('common.linkCopiedShort') : t('topbar.copyLink')
      }}</span>
    </Button>
  </InlineAlert>
</template>
