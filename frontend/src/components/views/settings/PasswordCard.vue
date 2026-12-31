<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import Input from '@/components/ui/Input.vue'
import { ApiError, api } from '@/lib/api'
import { MIN_PASSWORD_LENGTH, newPasswordProblem } from '@/lib/signIn'

/**
 * Mot de passe du compte connecté. La carte vit aussi dans le formulaire des paramètres :
 * elle n'a donc ni `<form>` ni champ `required`, et la touche Entrée ne valide qu'elle.
 */
const configured = ref<boolean | null>(null)
const loadError = ref('')
const error = ref('')
const success = ref('')
const busy = ref(false)
const draft = reactive({ current: '', next: '', confirmation: '' })

async function load() {
  loadError.value = ''
  try {
    configured.value = (await api.passwordStatus()).configured
  } catch {
    loadError.value = 'Impossible de charger l’état du mot de passe.'
  }
}

async function submit() {
  if (busy.value || configured.value === null) return
  success.value = ''
  error.value =
    configured.value && !draft.current
      ? 'Saisissez votre mot de passe actuel.'
      : newPasswordProblem(draft.next, draft.confirmation)
  if (error.value) return

  busy.value = true
  try {
    await api.changePassword({
      ...(configured.value ? { currentPassword: draft.current } : {}),
      newPassword: draft.next,
    })
    Object.assign(draft, { current: '', next: '', confirmation: '' })
    configured.value = true
    success.value = 'Mot de passe enregistré. Vos autres sessions sont fermées.'
  } catch (cause) {
    error.value =
      cause instanceof ApiError && cause.status === 403
        ? 'Déconnectez-vous puis reconnectez-vous avant de définir un mot de passe.'
        : cause instanceof Error
          ? cause.message
          : 'Enregistrement impossible.'
  } finally {
    busy.value = false
  }
}

onMounted(() => void load())
</script>

<template>
  <Card class="grid min-w-0 gap-4 p-4 sm:p-6" data-testid="password-card">
    <div>
      <h2 class="font-semibold">Mot de passe</h2>
      <p class="text-sm text-muted-foreground">
        {{
          configured === false
            ? 'Votre compte n’a pas de mot de passe. Définissez-en un pour vous connecter avec votre adresse e-mail.'
            : 'Changer le mot de passe déconnecte vos autres appareils.'
        }}
      </p>
    </div>

    <div v-if="loadError" class="grid justify-items-start gap-2" role="alert">
      <p class="text-sm text-destructive">{{ loadError }}</p>
      <Button type="button" variant="outline" @click="load">Réessayer</Button>
    </div>
    <div
      v-else-if="configured !== null"
      class="grid gap-3 sm:max-w-md"
      @keydown.enter.prevent="submit"
    >
      <label v-if="configured" class="grid gap-1 text-sm font-medium" for="current-password">
        Mot de passe actuel
        <Input
          id="current-password"
          v-model="draft.current"
          type="password"
          autocomplete="current-password"
          :disabled="busy"
        />
      </label>
      <label class="grid gap-1 text-sm font-medium" for="new-password">
        Nouveau mot de passe
        <Input
          id="new-password"
          v-model="draft.next"
          type="password"
          autocomplete="new-password"
          aria-describedby="new-password-help"
          :disabled="busy"
        />
      </label>
      <p id="new-password-help" class="text-sm text-muted-foreground">
        Au moins {{ MIN_PASSWORD_LENGTH }} caractères.
      </p>
      <label class="grid gap-1 text-sm font-medium" for="confirm-password">
        Confirmer le nouveau mot de passe
        <Input
          id="confirm-password"
          v-model="draft.confirmation"
          type="password"
          autocomplete="new-password"
          :disabled="busy"
        />
      </label>
      <Button type="button" class="w-full sm:w-auto" :disabled="busy" @click="submit">
        {{
          busy
            ? 'Enregistrement…'
            : configured
              ? 'Changer le mot de passe'
              : 'Définir le mot de passe'
        }}
      </Button>
    </div>

    <InlineAlert v-if="error" variant="error" role="alert">{{ error }}</InlineAlert>
    <InlineAlert v-if="success" variant="success" role="status">{{ success }}</InlineAlert>
  </Card>
</template>
