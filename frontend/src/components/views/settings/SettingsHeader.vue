<script lang="ts">
import { defineComponent } from 'vue'
import { RefreshCw } from '@lucide/vue'
import Button from '@/components/ui/Button.vue'
import { useInjectedViewContext } from '@/components/views/injectedView'
import { settingsViewKey } from '@/components/views/viewContexts'

export default defineComponent({
  components: {
    Button,
    RefreshCw,
  },
  setup() {
    return useInjectedViewContext(settingsViewKey)
  },
})
</script>

<template>
  <header class="mb-6 flex flex-wrap items-end justify-between gap-4">
    <div>
      <p class="text-sm text-muted-foreground">Configuration active sans redémarrage</p>
      <h2 class="mt-1 text-2xl font-semibold">Paramètres d’exécution</h2>
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <RouterLink
        to="/parametres/utilisateurs"
        class="ds-body-sm inline-flex h-10 items-center rounded-lg border border-line-input px-4 font-medium hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
        >Utilisateurs</RouterLink
      >
      <RouterLink
        to="/parametres/types"
        class="ds-body-sm inline-flex h-10 items-center rounded-lg border border-line-input px-4 font-medium hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
        >Types de tâches</RouterLink
      >
      <RouterLink
        to="/parametres/applications"
        class="ds-body-sm inline-flex h-10 items-center rounded-lg border border-line-input px-4 font-medium hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
        >Applications</RouterLink
      >
      <RouterLink
        to="/parametres/modeles"
        class="ds-body-sm inline-flex h-10 items-center rounded-lg border border-line-input px-4 font-medium hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
        >Modèles d’items</RouterLink
      >
      <RouterLink
        to="/parametres/connecteurs"
        class="ds-body-sm inline-flex h-10 items-center rounded-lg border border-line-input px-4 font-medium hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
        >Connecteurs</RouterLink
      >
      <Button variant="outline" :disabled="loading" @click="load"
        ><RefreshCw class="size-4" />Recharger</Button
      >
    </div>
  </header>
  <p
    v-if="error"
    role="alert"
    class="mb-4 rounded-lg bg-destructive/10 p-3 text-sm text-destructive"
  >
    {{ error }}
  </p>
  <p v-if="success" role="status" class="mb-4 rounded-lg bg-primary/10 p-3 text-sm text-primary">
    {{ success }}
  </p>
  <div v-if="loading" class="h-96 animate-pulse rounded-xl bg-muted" />
</template>
