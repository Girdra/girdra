<script setup lang="ts">
import PasskeysCard from '@/components/views/settings/PasskeysCard.vue'
import PasswordCard from '@/components/views/settings/PasswordCard.vue'
import { useAuth } from '@/composables/useAuth'
import { t } from '@/i18n'

/** Sign-in methods of the signed-in person, whatever their role. */
const { user } = useAuth()
</script>

<template>
  <div class="mx-auto grid w-full max-w-3xl grid-cols-[minmax(0,1fr)] gap-4">
    <p class="ds-body-sm text-fg-secondary">
      {{ t('profile.signedInAs', { email: user?.email }) }}
    </p>
    <PasswordCard />
    <PasskeysCard />
  </div>
</template>
