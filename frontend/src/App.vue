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
import { t } from '@/i18n'
const itemPanelHost = provideItemPanelHost()
const auth = useAuth()
watch(auth.user, (user) => {
  if (!user) itemPanelHost.reset()
})
const { theme } = useTheme()
const router = useRouter()
const route = useRoute()
const LIST_ROUTES = new Set(['list', 'lists'])
const pageKey = (current: { name?: unknown; path: string }) =>
  typeof current.name === 'string' && LIST_ROUTES.has(current.name) ? 'lists' : current.path
const SETUP_PATH = '/setup'
/** An empty instance only shows its setup screen, which closes once the owner exists. */
async function setupRequired(): Promise<boolean> {
  try {
    return (await api.setupStatus()).required === true
  } catch {
    return false
  }
}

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
  if (route.path !== '/login' && !route.meta.public) {
    void router.replace({ path: '/login', query: { returnTo: route.fullPath } })
  }
}

onMounted(async () => {
  window.addEventListener('girdra-auth-required', redirectToLogin)
  await auth.load()
  // A registered portal domain shows the portal, never the application.
  if (
    await api.publicHost().then(
      (host) => host.portal,
      () => false,
    )
  ) {
    await router.isReady()
    if (route.path !== '/portal') await router.replace('/portal')
    return
  }
  if (!auth.user.value) {
    // The first page may still be loading: without waiting, its public access would be unknown.
    await router.isReady()
    if (await setupRequired()) await router.replace(SETUP_PATH)
    else if (!route.meta.public || route.path === SETUP_PATH) await router.replace('/login')
  } else if (window.location.pathname === SETUP_PATH) {
    // `route` does not name this page yet: it loads on demand.
    await router.isReady()
    await router.replace('/')
  }
  if (auth.user.value && route.path === '/login') {
    // An application asks for an OIDC sign-in: the existing Girdra session is not enough (separate
    // authorization cookie), so the sign-in runs again with the return address. Only a provider can
    // do it alone; otherwise the page asks to sign in.
    const returnTo = oidcReturnTarget(route.query.returnTo)
    if (returnTo && (route.query.error || !(await canReplayProvider()))) return
    // Safeguard: a single restart per minute, so that it never loops if the OIDC cookie is refused.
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
      <p class="text-sm text-muted-foreground">{{ t('common.loading') }}</p>
    </div>
  </div>
  <RouterView v-else-if="route.meta.public" />
  <AppShell v-else-if="auth.user.value">
    <RouterView v-slot="{ Component, route: current }">
      <!--
        Key = path, except for lists: going from one list to another does not remount the page.
      -->
      <MotionSwitch kind="page">
        <div :key="pageKey(current)"><component :is="Component" /></div>
      </MotionSwitch>
    </RouterView>
    <ItemPanelHost :host="itemPanelHost" />
  </AppShell>
  <Toaster :theme="theme" position="bottom-right" />
</template>
