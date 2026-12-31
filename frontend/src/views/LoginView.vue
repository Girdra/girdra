<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import { Home, ShieldCheck } from '@lucide/vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import { useAuth } from '@/composables/useAuth'
import { ApiError, api } from '@/lib/api'
import { oidcReturnTarget } from '@/lib/oidcReturn'
import { browserRequestOptions, serializeAssertionCredential } from '@/lib/passkeys'

const { loginUrl } = useAuth()
const route = useRoute()
/** Le serveur renvoie ici une adresse Google vérifiée sans accès utilisateur à Girdra. */
const notInvited = computed(() => route.query.erreur === 'non-invite')
const returnTo = computed(() => oidcReturnTarget(route.query.returnTo))
const passkeysSupported = computed(
  () =>
    typeof navigator !== 'undefined' &&
    typeof PublicKeyCredential !== 'undefined' &&
    typeof navigator.credentials?.get === 'function',
)
const busy = ref<'google' | 'passkey' | ''>('')
const error = ref('')

function login() {
  const destination = new URL(loginUrl, window.location.origin)
  if (returnTo.value) destination.searchParams.set('returnTo', returnTo.value)
  window.location.assign(destination.pathname + destination.search)
}

function safeRedirect(value?: string): string {
  if (!value) return '/'
  try {
    const parsed = new URL(value, window.location.origin)
    if (
      parsed.origin === window.location.origin &&
      parsed.pathname === '/oauth/oidc/authorize' &&
      !parsed.hash
    ) {
      return parsed.pathname + parsed.search
    }
  } catch {
    // L’API ne doit jamais pouvoir transformer ce résultat en redirection externe.
  }
  return '/'
}

async function loginWithPasskey() {
  if (!passkeysSupported.value || busy.value) return
  busy.value = 'passkey'
  error.value = ''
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
    window.location.assign(safeRedirect(result.redirectTo))
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 429) {
      error.value = 'Trop de tentatives de connexion. Patientez un instant, puis réessayez.'
    } else {
      error.value = 'Connexion par clé d’accès impossible. Réessayez ou utilisez Google.'
    }
  } finally {
    busy.value = ''
  }
}
</script>

<template>
  <main class="grid min-h-screen lg:grid-cols-2">
    <section
      class="hidden bg-primary p-12 text-primary-foreground lg:flex lg:flex-col lg:justify-between"
    >
      <div class="flex items-center gap-3 text-xl font-bold">
        <span class="grid size-10 place-items-center rounded-xl bg-white/15"><Home /></span>
        Girdra
      </div>
      <div>
        <p class="max-w-lg text-4xl font-semibold tracking-tight">
          Vos tâches, workspaces et projets au même endroit.
        </p>
        <p class="mt-4 text-primary-foreground/75">
          Organisez votre travail dans des listes configurables et partagez les accès simplement.
        </p>
      </div>
      <p class="text-sm text-primary-foreground/60">Gestion privée et sécurisée</p>
    </section>

    <section class="grid place-items-center p-5">
      <Card class="w-full max-w-md p-6 sm:p-8">
        <div class="mb-8">
          <div
            class="mb-5 grid size-12 place-items-center rounded-xl bg-primary text-primary-foreground lg:hidden"
          >
            <Home />
          </div>
          <h1 class="text-2xl font-semibold">Bienvenue</h1>
          <p class="mt-2 text-sm text-muted-foreground">
            Connectez-vous avec une clé d’accès ou avec Google, le fournisseur de récupération du
            compte.
          </p>
        </div>
        <InlineAlert v-if="notInvited" variant="error" class="mb-4" data-testid="login-not-invited">
          Cette adresse Google n’a pas accès à Girdra. Demandez une invitation au propriétaire, puis
          reconnectez-vous avec l’adresse autorisée.
        </InlineAlert>
        <Button class="w-full" @click="login">
          <svg viewBox="0 0 24 24" class="size-5" aria-hidden="true">
            <path
              fill="currentColor"
              d="M21.35 12.2c0-.7-.06-1.2-.2-1.73H12v3.32h5.37a4.6 4.6 0 0 1-2 2.93v2.15h3.22c1.88-1.73 2.96-4.28 2.96-7.3l-.2-.37Z"
            />
            <path
              fill="currentColor"
              d="M12 21.7c2.7 0 4.95-.9 6.6-2.43l-3.22-2.55c-.9.6-2.05.97-3.38.97-2.6 0-4.8-1.75-5.6-4.1H3.07v2.22A9.97 9.97 0 0 0 12 21.7Z"
            />
          </svg>
          Continuer avec Google
        </Button>
        <Button
          v-if="passkeysSupported"
          class="mt-3 w-full"
          variant="outline"
          :disabled="busy !== ''"
          @click="loginWithPasskey"
        >
          {{ busy === 'passkey' ? 'Vérification en cours…' : 'Continuer avec une clé d’accès' }}
        </Button>
        <p v-else class="mt-3 text-center text-sm text-muted-foreground" role="status">
          La connexion par clé d’accès n’est pas disponible dans ce navigateur.
        </p>
        <InlineAlert v-if="error" class="mt-4" variant="error" role="alert">
          {{ error }}
        </InlineAlert>
        <p class="mt-6 flex items-center justify-center gap-2 text-xs text-muted-foreground">
          <ShieldCheck class="size-4" />
          Accès limité au propriétaire et aux membres invités
        </p>
      </Card>
    </section>
  </main>
</template>
