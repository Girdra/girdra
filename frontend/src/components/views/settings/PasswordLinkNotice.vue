<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Check, Copy } from '@lucide/vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import Button from '@/components/ui/Button.vue'
import { dateTime } from '@/lib/utils'
import type { HouseholdInviteResult } from '@/types/api'

/** Lien personnel que le propriétaire transmet lui-même, faute d'e-mail envoyé. */
const props = defineProps<{ result: HouseholdInviteResult }>()
const emit = defineEmits<{ dismiss: [] }>()

const copied = ref(false)
const copyFailed = ref(false)
const active = computed(() => props.result.member.status === 'active')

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
    :title="active ? 'Lien de mot de passe à transmettre' : 'Lien d’invitation à transmettre'"
    dismissible
    data-testid="password-link"
    @dismiss="emit('dismiss')"
  >
    <p>
      {{ result.mailDetail }} Envoyez vous-même ce lien personnel à {{ result.member.email }} pour
      choisir son mot de passe.
      <template v-if="result.linkExpiresAt">
        Il fonctionne une seule fois, jusqu’au {{ dateTime(result.linkExpiresAt) }}.
      </template>
    </p>
    <code class="mt-2 block break-all select-all">{{ result.link }}</code>
    <p v-if="copyFailed" role="alert" class="mt-2">
      Copie impossible : sélectionnez le lien ci-dessus.
    </p>
    <Button type="button" variant="outline" size="sm" class="mt-3" @click="copy">
      <component :is="copied ? Check : Copy" class="size-4" aria-hidden="true" />
      <span aria-live="polite">{{ copied ? 'Lien copié' : 'Copier le lien' }}</span>
    </Button>
  </InlineAlert>
</template>
