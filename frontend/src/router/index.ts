import { createRouter, createWebHistory } from 'vue-router'
import HomeView from '@/views/HomeView.vue'
import LoginView from '@/views/LoginView.vue'
import { canonicalListRedirect } from '@/composables/useListLocation'
import { legacyItemPath } from '@/lib/locations'
import { legacyConnectorPath, legacyGitHubReturn } from '@/lib/connectorCatalog'
const ListsView = () => import('@/views/ListsView.vue')
const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/connexion', name: 'connexion', component: LoginView, meta: { public: true } },
    {
      path: '/mot-de-passe',
      name: 'mot-de-passe',
      component: () => import('@/views/SetPasswordView.vue'),
      meta: { public: true },
    },
    {
      path: '/setup',
      name: 'setup',
      component: () => import('@/views/SetupView.vue'),
      meta: { public: true },
    },
    { path: '/', name: 'accueil', component: HomeView },
    {
      path: '/listes',
      name: 'listes',
      beforeEnter: canonicalListRedirect,
      component: ListsView,
    },
    // Adresse lisible d'une liste : slug de chaque niveau, à défaut son identifiant.
    {
      path: '/espaces/:segments+',
      name: 'liste',
      component: ListsView,
    },
    // Stable address of an item, by its public number: opens it in its list.
    {
      path: '/items/:publicId',
      name: 'element-public-id',
      component: () => import('@/views/ItemByPublicIdView.vue'),
    },
    // Former address, still present in messages, calendars and GitHub autolinks.
    { path: '/hs/:publicId', redirect: (to) => legacyItemPath(String(to.params.publicId)) },
    {
      path: '/archives',
      name: 'archives',
      component: () => import('@/views/ArchivedWorkspaceView.vue'),
    },
    {
      path: '/tableaux-de-bord',
      name: 'tableaux-de-bord-productivite',
      component: () => import('@/views/ProductivityDashboardView.vue'),
    },

    { path: '/options', redirect: '/parametres' },
    {
      path: '/notifications',
      name: 'notifications',
      component: () => import('@/views/NotificationsView.vue'),
    },
    {
      path: '/parametres',
      name: 'parametres',
      component: () => import('@/views/SettingsView.vue'),
    },
    {
      path: '/parametres/compte',
      name: 'parametres-compte',
      component: () => import('@/views/AccountView.vue'),
    },
    {
      path: '/parametres/automatisations',
      name: 'parametres-automatisations',
      component: () => import('@/views/WorkflowsView.vue'),
    },
    {
      path: '/parametres/connecteurs',
      name: 'parametres-connecteurs',
      beforeEnter: legacyGitHubReturn,
      component: () => import('@/views/connectors/ConnectorsListView.vue'),
    },
    // L'écran d'un connecteur vit dans son app (GitHub) : l'ancienne adresse y redirige.
    { path: '/parametres/connecteurs/:slug', redirect: legacyConnectorPath },
    { path: '/apps', name: 'apps', component: () => import('@/views/apps/AppsView.vue') },
    {
      path: '/apps/github',
      component: () => import('@/views/apps/GitHubAppView.vue'),
      children: [
        { path: '', name: 'app-github', redirect: { name: 'app-github-pull-requests' } },
        {
          path: 'pull-requests',
          name: 'app-github-pull-requests',
          component: () => import('@/views/GitHubPullRequestsView.vue'),
        },
        {
          path: 'journal',
          name: 'app-github-journal',
          component: () => import('@/views/GitHubWebhookJournalView.vue'),
        },
        {
          path: 'connecteur',
          name: 'app-github-connecteur',
          component: () => import('@/views/connectors/GitHubConnectorView.vue'),
        },
      ],
    },
    {
      path: '/apps/calendrier',
      name: 'app-calendrier',
      component: () => import('@/views/apps/CalendarAppView.vue'),
    },
    { path: '/github/pull-requests', redirect: { name: 'app-github-pull-requests' } },
    {
      path: '/parametres/types',
      name: 'parametres-types',
      component: () => import('@/views/TaskTypesView.vue'),
    },
    { path: '/parametres/foyer', redirect: '/parametres/utilisateurs' },
    {
      path: '/parametres/utilisateurs',
      name: 'parametres-utilisateurs',
      component: () => import('@/views/UsersView.vue'),
    },
    {
      path: '/parametres/applications',
      name: 'parametres-applications',
      component: () => import('@/views/OIDCApplicationsView.vue'),
    },
    {
      path: '/parametres/modeles',
      name: 'parametres-modeles',
      component: () => import('@/views/ItemTemplatesView.vue'),
    },
    // Planche des composants du design system : développement uniquement.
    ...(import.meta.env.DEV
      ? [
          {
            path: '/design-system',
            name: 'design-system',
            component: () => import('@/views/DesignSystemView.vue'),
          },
        ]
      : []),

    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
})
export default router
