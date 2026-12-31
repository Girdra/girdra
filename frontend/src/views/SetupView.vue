<script setup lang="ts">
import { computed, ref } from 'vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import PublicPageLayout from '@/components/layout/PublicPageLayout.vue'
import Button from '@/components/ui/Button.vue'
import Input from '@/components/ui/Input.vue'
import { Checkbox } from '@/components/ui/checkbox'
import { ApiError, api } from '@/lib/api'
import { MIN_PASSWORD_LENGTH, rememberSignInMethod } from '@/lib/signIn'
import { t } from '@/i18n'

/** First screen of an empty instance. The code from the API log proves access to the server. */
const currentOrigin = window.location.origin
const code = ref('')
const email = ref('')
const password = ref('')
const confirmation = ref('')
const address = ref(currentOrigin)
const sampleData = ref(false)
const error = ref('')
const busy = ref(false)
const signInAddress = ref('')

/** Origin as browsers send it, or an empty string for anything but a plain web address. */
const publicAddress = computed(() => {
  try {
    const url = new URL(address.value.trim())
    const plain = !url.username && !url.password && url.pathname === '/' && !url.search && !url.hash
    return plain && /^https?:$/.test(url.protocol) ? url.origin : ''
  } catch {
    return ''
  }
})
const movesAway = computed(
  () => publicAddress.value !== '' && publicAddress.value !== currentOrigin,
)

function problem(): string {
  if (!code.value.trim()) return t('setup.error.code')
  if (!/^[^\s@]+@[^\s@]+$/.test(email.value.trim())) return t('setup.error.email')
  if ([...password.value].length < MIN_PASSWORD_LENGTH)
    return t('setup.error.passwordLength', { length: MIN_PASSWORD_LENGTH })
  if (password.value !== confirmation.value) return t('password.mismatch')
  if (!publicAddress.value) return t('setup.error.address')
  return ''
}

function failure(cause: unknown): string {
  if (!(cause instanceof ApiError)) return t('setup.error.unavailable')
  if (cause.status === 403) return t('setup.error.wrongCode')
  if (cause.status === 410) return t('setup.error.closed')
  if (cause.status === 429) return t('setup.error.tooMany')
  return cause.status === 422 ? cause.message : t('setup.error.unavailable')
}

const openSignIn = () => window.location.assign(signInAddress.value)

async function submit() {
  if (busy.value) return
  error.value = problem()
  if (error.value) return

  busy.value = true
  try {
    await api.completeSetup({
      code: code.value.trim(),
      email: email.value.trim(),
      password: password.value,
      publicAddress: publicAddress.value,
      sampleData: sampleData.value,
    })
  } catch (cause) {
    error.value = failure(cause)
    busy.value = false
    return
  }

  try {
    if (movesAway.value) throw new Error('sign-in happens at another address')
    await api.passwordLogin({ email: email.value.trim(), password: password.value })
    rememberSignInMethod('password')
    window.location.assign('/')
  } catch {
    // The account exists: the sign-in page is enough to go on.
    signInAddress.value = `${publicAddress.value}/login`
    password.value = ''
    confirmation.value = ''
  }
}
</script>

<template>
  <PublicPageLayout :title="t('setup.title')" :description="t('setup.description')">
    <div v-if="signInAddress" class="grid gap-4" data-testid="setup-done">
      <InlineAlert variant="success">{{ t('setup.done') }}</InlineAlert>
      <Button @click="openSignIn">{{ t('setPassword.goToLogin') }}</Button>
    </div>

    <form v-else class="grid gap-4" novalidate @submit.prevent="submit">
      <div class="grid gap-1.5">
        <label class="text-sm font-medium" for="setup-code">{{ t('setup.code') }}</label>
        <Input
          id="setup-code"
          v-model="code"
          class="font-mono"
          autocomplete="off"
          autocapitalize="characters"
          spellcheck="false"
          aria-describedby="setup-code-help"
          :disabled="busy"
        />
        <p id="setup-code-help" class="text-sm text-muted-foreground">
          {{ t('setup.codeHelp') }}
          <code class="whitespace-nowrap">{{ t('setup.codeCommand') }}</code>
        </p>
      </div>
      <label class="grid gap-1.5 text-sm font-medium" for="setup-email">
        {{ t('setup.email') }}
        <Input
          id="setup-email"
          v-model="email"
          type="email"
          autocomplete="username"
          :disabled="busy"
        />
      </label>
      <div class="grid gap-1.5">
        <label class="text-sm font-medium" for="setup-password">{{ t('password.title') }}</label>
        <Input
          id="setup-password"
          v-model="password"
          type="password"
          autocomplete="new-password"
          aria-describedby="setup-password-help"
          :disabled="busy"
        />
        <p id="setup-password-help" class="text-sm text-muted-foreground">
          {{ t('setup.passwordHelp', { length: MIN_PASSWORD_LENGTH }) }}
        </p>
      </div>
      <label class="grid gap-1.5 text-sm font-medium" for="setup-confirmation">
        {{ t('setPassword.confirm') }}
        <Input
          id="setup-confirmation"
          v-model="confirmation"
          type="password"
          autocomplete="new-password"
          :disabled="busy"
        />
      </label>
      <div class="grid gap-1.5">
        <label class="text-sm font-medium" for="setup-address">{{ t('setup.address') }}</label>
        <Input
          id="setup-address"
          v-model="address"
          type="url"
          inputmode="url"
          autocomplete="off"
          aria-describedby="setup-address-help"
          :disabled="busy"
        />
        <p id="setup-address-help" class="text-sm text-muted-foreground">
          {{ t('setup.addressHelp') }}
        </p>
        <InlineAlert v-if="movesAway" variant="warning" data-testid="setup-other-address">
          {{ t('setup.otherAddress', { address: currentOrigin }) }}
        </InlineAlert>
      </div>
      <div class="flex items-start gap-3">
        <Checkbox
          id="setup-sample-data"
          v-model="sampleData"
          class="mt-0.5"
          aria-describedby="setup-sample-data-help"
          :disabled="busy"
        />
        <div class="grid gap-1">
          <label class="text-sm font-medium" for="setup-sample-data">{{
            t('setup.sampleData')
          }}</label>
          <p id="setup-sample-data-help" class="text-sm text-muted-foreground">
            {{ t('setup.sampleDataHelp') }}
          </p>
        </div>
      </div>
      <InlineAlert v-if="error" variant="error" data-testid="setup-error">{{ error }}</InlineAlert>
      <Button type="submit" class="w-full" :disabled="busy">
        {{ busy ? t('setup.submitting') : t('setup.submit') }}
      </Button>
    </form>
  </PublicPageLayout>
</template>
