<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import PublicPageLayout from '@/components/layout/PublicPageLayout.vue'
import Button from '@/components/ui/Button.vue'
import Input from '@/components/ui/Input.vue'
import { ApiError, api } from '@/lib/api'
import { MIN_PASSWORD_LENGTH, newPasswordProblem, rememberSignInMethod } from '@/lib/signIn'
import type { PasswordLink } from '@/types/api'
import { t } from '@/i18n'

/**
 * Password choice from a personal link (invitation or recovery). The token is in the fragment of
 * the address: the browser therefore never sends it to a server.
 */
const route = useRoute()
const router = useRouter()

let token = ''
const link = ref<PasswordLink | null>(null)
const loading = ref(true)
const invalid = ref(false)
const password = ref('')
const confirmation = ref('')
const error = ref('')
const busy = ref(false)

const description = computed(() =>
  link.value?.purpose === 'invitation' ? t('setPassword.invitedHint') : t('setPassword.resetHint'),
)

async function open(value: string) {
  token = value
  loading.value = true
  invalid.value = false
  error.value = ''
  link.value = null
  try {
    link.value = await api.inspectPasswordLink(value)
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 404) invalid.value = true
    else error.value = cause instanceof Error ? cause.message : t('setPassword.unreadable')
  } finally {
    loading.value = false
  }
}

watch(
  () => route.hash,
  (hash) => {
    if (hash) {
      // The token stays neither in the address bar nor in the history.
      void router.replace({ path: route.path, hash: '' })
      void open(hash.slice(1))
    } else if (!token) {
      loading.value = false
      invalid.value = true
    }
  },
  { immediate: true },
)

async function submit() {
  if (!link.value || busy.value) return
  error.value = newPasswordProblem(password.value, confirmation.value)
  if (error.value) return

  busy.value = true
  try {
    await api.redeemPasswordLink(token, password.value)
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 404) {
      link.value = null
      invalid.value = true
    } else {
      error.value = cause instanceof Error ? cause.message : t('githubMapping.saveFailed')
    }
    busy.value = false
    return
  }

  try {
    await api.passwordLogin({ email: link.value.email, password: password.value })
    rememberSignInMethod('password')
    window.location.assign('/')
  } catch {
    // The password is saved: the sign-in page is enough from there.
    await router.replace({ path: '/login', query: { info: 'password-saved' } })
  }
}
</script>

<template>
  <PublicPageLayout :title="t('setPassword.title')" :description="description">
    <p v-if="loading" role="status" class="text-sm text-muted-foreground">
      {{ t('setPassword.loading') }}
    </p>

    <div v-else-if="invalid" class="grid gap-4">
      <InlineAlert variant="error" role="alert" data-testid="password-link-invalid">
        {{ t('setPassword.expired') }}
      </InlineAlert>
      <Button variant="outline" @click="router.push('/login')">{{
        t('setPassword.goToLogin')
      }}</Button>
    </div>

    <form v-else-if="link" class="grid gap-4" novalidate @submit.prevent="submit">
      <label class="grid gap-1.5 text-sm font-medium" for="account-email">
        {{ t('common.emailAddress') }}
        <Input
          id="account-email"
          :model-value="link.email"
          type="email"
          autocomplete="username"
          readonly
        />
      </label>
      <label class="grid gap-1.5 text-sm font-medium" for="new-password">
        {{ t('password.new') }}
        <Input
          id="new-password"
          v-model="password"
          type="password"
          autocomplete="new-password"
          aria-describedby="new-password-help"
          :disabled="busy"
        />
      </label>
      <p id="new-password-help" class="-mt-2 text-sm text-muted-foreground">
        {{ t('password.minimum', { number: MIN_PASSWORD_LENGTH }) }}
      </p>
      <label class="grid gap-1.5 text-sm font-medium" for="confirm-password">
        {{ t('setPassword.confirm') }}
        <Input
          id="confirm-password"
          v-model="confirmation"
          type="password"
          autocomplete="new-password"
          :disabled="busy"
        />
      </label>
      <Button type="submit" class="w-full" :disabled="busy">
        {{ busy ? t('common.saving') : t('setPassword.submit') }}
      </Button>
    </form>

    <InlineAlert v-if="error" class="mt-4" variant="error" role="alert">{{ error }}</InlineAlert>
  </PublicPageLayout>
</template>
