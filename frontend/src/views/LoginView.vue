<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import PublicPageLayout from '@/components/layout/PublicPageLayout.vue'
import Button from '@/components/ui/Button.vue'
import Input from '@/components/ui/Input.vue'
import { useAuth } from '@/composables/useAuth'
import { ApiError, api } from '@/lib/api'
import { oidcReturnTarget } from '@/lib/oidcReturn'
import { browserRequestOptions, serializeAssertionCredential } from '@/lib/passkeys'
import { rememberSignInMethod } from '@/lib/signIn'
import type { SignInMethods } from '@/types/api'
import { t } from '@/i18n'

const { loginUrl } = useAuth()
const route = useRoute()
/** The server sends here an address verified by the provider but without access to Girdra. */
const notInvited = computed(() => route.query.error === 'not-invited')
const REDIRECT_ERRORS: Record<string, string> = {
  'oidc-unavailable': t('login.providerUnavailable'),
  'email-not-verified': t('login.emailUnverified'),
}
const redirectError = computed(() => REDIRECT_ERRORS[String(route.query.error)] ?? '')
const passwordSaved = computed(() => route.query.info === 'password-saved')
const returnTo = computed(() => oidcReturnTarget(route.query.returnTo))
const passkeysSupported = computed(
  () =>
    typeof navigator !== 'undefined' &&
    typeof PublicKeyCredential !== 'undefined' &&
    typeof navigator.credentials?.get === 'function',
)
const methods = ref<SignInMethods | null>(null)
const email = ref('')
const password = ref('')
const recovering = ref(false)
const busy = ref<'password' | 'passkey' | 'recovery' | ''>('')
const error = ref('')
const info = ref('')

onMounted(async () => {
  try {
    methods.value = await api.signInMethods()
  } catch {
    // Password and passkey stay on offer; only the OIDC provider depends on it.
  }
})

function loginWithProvider() {
  rememberSignInMethod('oidc')
  const destination = new URL(loginUrl, window.location.origin)
  if (returnTo.value) destination.searchParams.set('returnTo', returnTo.value)
  window.location.assign(destination.pathname + destination.search)
}

/** The API must never be able to turn its result into an external redirect. */
const finish = (redirectTo?: string) => window.location.assign(oidcReturnTarget(redirectTo) || '/')

const failure = (cause: unknown, fallback: string) =>
  cause instanceof ApiError && cause.status === 429
    ? t('login.tooManyAttempts')
    : cause instanceof ApiError && (cause.status === 0 || cause.status >= 500)
      ? cause.message
      : fallback

async function loginWithPassword() {
  if (busy.value) return
  info.value = ''
  if (!email.value.trim() || !password.value) {
    error.value = t('login.enterCredentials')
    return
  }
  busy.value = 'password'
  error.value = ''
  try {
    const result = await api.passwordLogin({
      email: email.value.trim(),
      password: password.value,
      ...(returnTo.value ? { returnTo: returnTo.value } : {}),
    })
    rememberSignInMethod('password')
    finish(result.redirectTo)
  } catch (cause) {
    password.value = ''
    error.value = failure(cause, t('login.wrongCredentials'))
  } finally {
    busy.value = ''
  }
}

async function requestRecovery() {
  if (busy.value) return
  if (!email.value.trim()) {
    error.value = t('login.enterEmail')
    return
  }
  busy.value = 'recovery'
  error.value = ''
  try {
    await api.requestPasswordRecovery(email.value.trim())
    recovering.value = false
    info.value = t('login.linkSent')
  } catch (cause) {
    error.value = failure(cause, t('login.sendFailed'))
  } finally {
    busy.value = ''
  }
}

function toggleRecovery(value: boolean) {
  recovering.value = value
  error.value = ''
  info.value = ''
}

async function loginWithPasskey() {
  if (!passkeysSupported.value || busy.value) return
  busy.value = 'passkey'
  error.value = ''
  info.value = ''
  try {
    const options = await api.getPasskeyLoginOptions(returnTo.value || undefined)
    const credential = await navigator.credentials.get({
      publicKey: browserRequestOptions(options),
    })
    if (
      !credential ||
      credential.type !== 'public-key' ||
      !('rawId' in credential) ||
      !('response' in credential)
    ) {
      throw new Error(t('login.interrupted'))
    }
    const result = await api.verifyPasskeyLogin({
      challengeId: options.challengeId,
      credential: serializeAssertionCredential(credential as PublicKeyCredential),
    })
    rememberSignInMethod('passkey')
    finish(result.redirectTo)
  } catch (cause) {
    error.value = failure(cause, t('login.passkeyFailed'))
  } finally {
    busy.value = ''
  }
}
</script>

<template>
  <PublicPageLayout
    :title="t('login.welcome')"
    :description="recovering ? t('login.recoverHint') : t('login.hint')"
  >
    <InlineAlert v-if="notInvited" variant="error" class="mb-4" data-testid="login-not-invited">
      {{ t('login.denied') }}
    </InlineAlert>
    <InlineAlert v-else-if="redirectError" variant="error" class="mb-4" role="alert">
      {{ redirectError }}
    </InlineAlert>
    <InlineAlert v-if="passwordSaved && !error" variant="success" class="mb-4" role="status">
      {{ t('login.passwordSaved') }}
    </InlineAlert>
    <InlineAlert v-if="info" variant="info" class="mb-4" role="status">{{ info }}</InlineAlert>
    <InlineAlert v-if="error" variant="error" class="mb-4" role="alert">{{ error }}</InlineAlert>

    <form v-if="recovering" class="grid gap-4" novalidate @submit.prevent="requestRecovery">
      <label class="grid gap-1.5 text-sm font-medium" for="login-email">
        {{ t('common.emailAddress') }}
        <Input id="login-email" v-model="email" type="email" autocomplete="username" />
      </label>
      <Button type="submit" class="w-full" :disabled="busy !== ''">
        {{ busy === 'recovery' ? t('login.sending') : t('login.sendLink') }}
      </Button>
      <Button type="button" variant="ghost" class="w-full" @click="toggleRecovery(false)">
        {{ t('login.back') }}
      </Button>
    </form>

    <template v-else>
      <form class="grid gap-4" novalidate @submit.prevent="loginWithPassword">
        <label class="grid gap-1.5 text-sm font-medium" for="login-email">
          {{ t('common.emailAddress') }}
          <Input id="login-email" v-model="email" type="email" autocomplete="username" />
        </label>
        <label class="grid gap-1.5 text-sm font-medium" for="login-password">
          {{ t('password.title') }}
          <Input
            id="login-password"
            v-model="password"
            type="password"
            autocomplete="current-password"
          />
        </label>
        <Button type="submit" class="w-full" :disabled="busy !== ''">
          {{ busy === 'password' ? t('login.signingIn') : t('login.submit') }}
        </Button>
        <Button
          v-if="methods?.passwordRecovery"
          type="button"
          variant="ghost"
          class="w-full"
          @click="toggleRecovery(true)"
        >
          {{ t('login.forgotten') }}
        </Button>
      </form>

      <div class="my-5 flex items-center gap-3 text-xs text-muted-foreground" aria-hidden="true">
        <span class="h-px flex-1 bg-border" />{{ t('login.or')
        }}<span class="h-px flex-1 bg-border" />
      </div>

      <Button
        v-if="passkeysSupported"
        class="w-full"
        variant="outline"
        :disabled="busy !== ''"
        @click="loginWithPasskey"
      >
        {{ busy === 'passkey' ? t('login.verifying') : t('login.withPasskey') }}
      </Button>
      <p v-else class="text-center text-sm text-muted-foreground" role="status">
        {{ t('login.passkeyUnsupported') }}
      </p>
      <Button
        v-if="methods?.oidc.enabled"
        class="mt-3 w-full"
        variant="outline"
        :disabled="busy !== ''"
        @click="loginWithProvider"
      >
        {{ t('login.withProvider', { provider: methods.oidc.name || t('login.oidcProvider') }) }}
      </Button>
    </template>
  </PublicPageLayout>
</template>
