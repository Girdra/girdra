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

const { loginUrl } = useAuth()
const route = useRoute()
/** Le serveur renvoie ici une adresse vérifiée par le fournisseur mais sans accès à Girdra. */
const notInvited = computed(() => route.query.erreur === 'non-invite')
const REDIRECT_ERRORS: Record<string, string> = {
  'oidc-indisponible':
    'Le fournisseur de connexion ne répond pas. Réessayez plus tard ou utilisez un autre moyen.',
  'email-non-verifie':
    'Le fournisseur de connexion n’a pas vérifié votre adresse e-mail. Vérifiez-la chez lui, puis réessayez.',
}
const redirectError = computed(() => REDIRECT_ERRORS[String(route.query.erreur)] ?? '')
const passwordSaved = computed(() => route.query.info === 'mot-de-passe-enregistre')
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
    // Mot de passe et clé d'accès restent proposés ; seul le fournisseur OIDC en dépend.
  }
})

function loginWithProvider() {
  rememberSignInMethod('oidc')
  const destination = new URL(loginUrl, window.location.origin)
  if (returnTo.value) destination.searchParams.set('returnTo', returnTo.value)
  window.location.assign(destination.pathname + destination.search)
}

/** L'API ne doit jamais pouvoir transformer son résultat en redirection externe. */
const finish = (redirectTo?: string) => window.location.assign(oidcReturnTarget(redirectTo) || '/')

const failure = (cause: unknown, fallback: string) =>
  cause instanceof ApiError && cause.status === 429
    ? 'Trop de tentatives de connexion. Patientez quelques minutes, puis réessayez.'
    : cause instanceof ApiError && (cause.status === 0 || cause.status >= 500)
      ? cause.message
      : fallback

async function loginWithPassword() {
  if (busy.value) return
  info.value = ''
  if (!email.value.trim() || !password.value) {
    error.value = 'Saisissez votre adresse e-mail et votre mot de passe.'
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
    error.value = failure(cause, 'Adresse e-mail ou mot de passe incorrect.')
  } finally {
    busy.value = ''
  }
}

async function requestRecovery() {
  if (busy.value) return
  if (!email.value.trim()) {
    error.value = 'Saisissez votre adresse e-mail.'
    return
  }
  busy.value = 'recovery'
  error.value = ''
  try {
    await api.requestPasswordRecovery(email.value.trim())
    recovering.value = false
    info.value =
      'Si cette adresse a accès à Girdra, un lien pour choisir un nouveau mot de passe vient d’y être envoyé.'
  } catch (cause) {
    error.value = failure(cause, 'Envoi impossible. Vérifiez l’adresse, puis réessayez.')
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
      throw new Error('Connexion interrompue.')
    }
    const result = await api.verifyPasskeyLogin({
      challengeId: options.challengeId,
      credential: serializeAssertionCredential(credential as PublicKeyCredential),
    })
    rememberSignInMethod('passkey')
    finish(result.redirectTo)
  } catch (cause) {
    error.value = failure(
      cause,
      'Connexion par clé d’accès impossible. Réessayez ou utilisez un autre moyen.',
    )
  } finally {
    busy.value = ''
  }
}
</script>

<template>
  <PublicPageLayout
    title="Bienvenue"
    :description="
      recovering
        ? 'Recevez par e-mail un lien pour choisir un nouveau mot de passe.'
        : 'Connectez-vous à votre compte Girdra.'
    "
  >
    <InlineAlert v-if="notInvited" variant="error" class="mb-4" data-testid="login-not-invited">
      Cette adresse n’a pas accès à Girdra. Demandez une invitation au propriétaire, puis
      reconnectez-vous avec l’adresse autorisée.
    </InlineAlert>
    <InlineAlert v-else-if="redirectError" variant="error" class="mb-4" role="alert">
      {{ redirectError }}
    </InlineAlert>
    <InlineAlert v-if="passwordSaved && !error" variant="success" class="mb-4" role="status">
      Votre mot de passe est enregistré. Connectez-vous avec.
    </InlineAlert>
    <InlineAlert v-if="info" variant="info" class="mb-4" role="status">{{ info }}</InlineAlert>
    <InlineAlert v-if="error" variant="error" class="mb-4" role="alert">{{ error }}</InlineAlert>

    <form v-if="recovering" class="grid gap-4" novalidate @submit.prevent="requestRecovery">
      <label class="grid gap-1.5 text-sm font-medium" for="login-email">
        Adresse e-mail
        <Input id="login-email" v-model="email" type="email" autocomplete="username" />
      </label>
      <Button type="submit" class="w-full" :disabled="busy !== ''">
        {{ busy === 'recovery' ? 'Envoi en cours…' : 'Recevoir un lien' }}
      </Button>
      <Button type="button" variant="ghost" class="w-full" @click="toggleRecovery(false)">
        Retour à la connexion
      </Button>
    </form>

    <template v-else>
      <form class="grid gap-4" novalidate @submit.prevent="loginWithPassword">
        <label class="grid gap-1.5 text-sm font-medium" for="login-email">
          Adresse e-mail
          <Input id="login-email" v-model="email" type="email" autocomplete="username" />
        </label>
        <label class="grid gap-1.5 text-sm font-medium" for="login-password">
          Mot de passe
          <Input
            id="login-password"
            v-model="password"
            type="password"
            autocomplete="current-password"
          />
        </label>
        <Button type="submit" class="w-full" :disabled="busy !== ''">
          {{ busy === 'password' ? 'Connexion en cours…' : 'Se connecter' }}
        </Button>
        <Button
          v-if="methods?.passwordRecovery"
          type="button"
          variant="ghost"
          class="w-full"
          @click="toggleRecovery(true)"
        >
          Mot de passe oublié ?
        </Button>
      </form>

      <div class="my-5 flex items-center gap-3 text-xs text-muted-foreground" aria-hidden="true">
        <span class="h-px flex-1 bg-border" />ou<span class="h-px flex-1 bg-border" />
      </div>

      <Button
        v-if="passkeysSupported"
        class="w-full"
        variant="outline"
        :disabled="busy !== ''"
        @click="loginWithPasskey"
      >
        {{ busy === 'passkey' ? 'Vérification en cours…' : 'Continuer avec une clé d’accès' }}
      </Button>
      <p v-else class="text-center text-sm text-muted-foreground" role="status">
        La connexion par clé d’accès n’est pas disponible dans ce navigateur.
      </p>
      <Button
        v-if="methods?.oidc.enabled"
        class="mt-3 w-full"
        variant="outline"
        :disabled="busy !== ''"
        @click="loginWithProvider"
      >
        Continuer avec {{ methods.oidc.name || 'le fournisseur OIDC' }}
      </Button>
    </template>
  </PublicPageLayout>
</template>
