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

/**
 * Choix du mot de passe depuis un lien personnel (invitation ou récupération). Le jeton est
 * dans le fragment de l'adresse : le navigateur ne l'envoie donc jamais à un serveur.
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
  link.value?.purpose === 'invitation'
    ? 'Vous êtes invité sur Girdra. Choisissez le mot de passe de votre compte.'
    : 'Choisissez le nouveau mot de passe de votre compte. Vos sessions ouvertes seront fermées.',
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
    else error.value = cause instanceof Error ? cause.message : 'Lien illisible.'
  } finally {
    loading.value = false
  }
}

watch(
  () => route.hash,
  (hash) => {
    if (hash) {
      // Le jeton ne reste ni dans la barre d'adresse ni dans l'historique.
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
      error.value = cause instanceof Error ? cause.message : 'Enregistrement impossible.'
    }
    busy.value = false
    return
  }

  try {
    await api.passwordLogin({ email: link.value.email, password: password.value })
    rememberSignInMethod('password')
    window.location.assign('/')
  } catch {
    // Le mot de passe est enregistré : la page de connexion suffit pour la suite.
    await router.replace({ path: '/connexion', query: { info: 'mot-de-passe-enregistre' } })
  }
}
</script>

<template>
  <PublicPageLayout title="Choisir un mot de passe" :description="description">
    <p v-if="loading" role="status" class="text-sm text-muted-foreground">Lecture du lien…</p>

    <div v-else-if="invalid" class="grid gap-4">
      <InlineAlert variant="error" role="alert" data-testid="password-link-invalid">
        Ce lien n’est plus valable : il a expiré ou a déjà servi. Demandez-en un nouveau.
      </InlineAlert>
      <Button variant="outline" @click="router.push('/connexion')">Aller à la connexion</Button>
    </div>

    <form v-else-if="link" class="grid gap-4" novalidate @submit.prevent="submit">
      <label class="grid gap-1.5 text-sm font-medium" for="account-email">
        Adresse e-mail
        <Input
          id="account-email"
          :model-value="link.email"
          type="email"
          autocomplete="username"
          readonly
        />
      </label>
      <label class="grid gap-1.5 text-sm font-medium" for="new-password">
        Nouveau mot de passe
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
        Au moins {{ MIN_PASSWORD_LENGTH }} caractères.
      </p>
      <label class="grid gap-1.5 text-sm font-medium" for="confirm-password">
        Confirmer le mot de passe
        <Input
          id="confirm-password"
          v-model="confirmation"
          type="password"
          autocomplete="new-password"
          :disabled="busy"
        />
      </label>
      <Button type="submit" class="w-full" :disabled="busy">
        {{ busy ? 'Enregistrement…' : 'Enregistrer et se connecter' }}
      </Button>
    </form>

    <InlineAlert v-if="error" class="mt-4" variant="error" role="alert">{{ error }}</InlineAlert>
  </PublicPageLayout>
</template>
