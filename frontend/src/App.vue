<script setup lang="ts">
import { onBeforeUnmount, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AppShell from '@/components/layout/AppShell.vue'
import ItemPanelHost from '@/components/views/lists/ItemPanelHost.vue'
import { provideItemPanelHost } from '@/composables/itemPanelHost'
import MotionSwitch from '@/components/ui/MotionSwitch.vue'
import { Toaster } from '@/components/ui/sonner'
import { useAuth } from '@/composables/useAuth'
import { useTheme } from '@/composables/useTheme'
import { api } from '@/lib/api'
import { lastSignInMethod } from '@/lib/signIn'
import { oidcReturnTarget } from '@/lib/oidcReturn'
import { clearOfflineData } from '@/pwa/offlineStore'
const itemPanelHost = provideItemPanelHost()
const auth = useAuth()
watch(auth.user, (user) => {
  if (!user) itemPanelHost.reset()
})
const { theme } = useTheme()
const router = useRouter()
const route = useRoute()
const LIST_ROUTES = new Set(['liste', 'listes'])
const pageKey = (current: { name?: unknown; path: string }) =>
  typeof current.name === 'string' && LIST_ROUTES.has(current.name) ? 'listes' : current.path
async function canReplayProvider(): Promise<boolean> {
  if (lastSignInMethod() === 'password') return false
  try {
    return (await api.signInMethods()).oidc.enabled
  } catch {
    return false
  }
}

function redirectToLogin() {
  void clearOfflineData()
  if (route.path !== '/connexion' && !route.meta.public) {
    void router.replace({ path: '/connexion', query: { returnTo: route.fullPath } })
  }
}

onMounted(async () => {
  window.addEventListener('girdra-auth-required', redirectToLogin)
  await auth.load()
  if (!auth.user.value) {
    // La première page peut encore se charger : sans attendre, son accès public serait inconnu.
    await router.isReady()
    if (!route.meta.public) await router.replace('/connexion')
  }
  if (auth.user.value && route.path === '/connexion') {
    // Une application demande une connexion OIDC : la session Girdra existante ne
    // suffit pas (cookie d'autorisation distinct), on rejoue la connexion avec le retour.
    // Seul un fournisseur peut la rejouer seul ; sinon la page demande de s'identifier.
    const returnTo = oidcReturnTarget(route.query.returnTo)
    if (returnTo && (route.query.erreur || !(await canReplayProvider()))) return
    // Garde-fou : une seule relance par minute, pour ne jamais boucler si le cookie OIDC est refusé.
    const last = Number(sessionStorage.getItem('house-oidc-retry') ?? 0)
    if (returnTo && Date.now() - last > 60_000) {
      sessionStorage.setItem('house-oidc-retry', String(Date.now()))
      const destination = new URL(auth.loginUrl, window.location.origin)
      destination.searchParams.set('returnTo', returnTo)
      window.location.assign(destination.pathname + destination.search)
      return
    }
    await router.replace('/')
  }
})

onBeforeUnmount(() => window.removeEventListener('girdra-auth-required', redirectToLogin))
</script>
<template>
  <div v-if="auth.loading.value" class="grid min-h-screen place-items-center">
    <div class="text-center">
      <div
        class="mx-auto mb-3 size-8 animate-spin rounded-full border-2 border-muted border-t-primary"
      />
      <p class="text-sm text-muted-foreground">Chargement…</p>
    </div>
  </div>
  <RouterView v-else-if="route.meta.public" />
  <AppShell v-else-if="auth.user.value">
    <RouterView v-slot="{ Component, route: current }">
      <!-- Clé = chemin, sauf pour les listes : passer d'une liste à l'autre ne remonte pas la page. -->
      <MotionSwitch kind="page">
        <div :key="pageKey(current)"><component :is="Component" /></div>
      </MotionSwitch>
    </RouterView>
    <ItemPanelHost :host="itemPanelHost" />
  </AppShell>
  <Toaster :theme="theme" position="bottom-right" />
</template>
