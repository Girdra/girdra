import { createRouter, createWebHistory } from 'vue-router'
import HomeView from '@/views/HomeView.vue'
import LoginView from '@/views/LoginView.vue'
import { canonicalListRedirect } from '@/composables/useListLocation'
import { legacyGitHubReturn } from '@/lib/connectorCatalog'
import { legacyRoutes } from './legacyPaths'
const ListsView = () => import('@/views/ListsView.vue')
const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/login', name: 'login', component: LoginView, meta: { public: true } },
    {
      path: '/set-password',
      name: 'set-password',
      component: () => import('@/views/SetPasswordView.vue'),
      meta: { public: true },
    },
    {
      path: '/setup',
      name: 'setup',
      component: () => import('@/views/SetupView.vue'),
      meta: { public: true },
    },
    // The public portal: no session, no application shell.
    {
      path: '/portal',
      name: 'portal',
      component: () => import('@/views/PortalView.vue'),
      meta: { public: true },
    },
    { path: '/', name: 'home', component: HomeView },
    {
      path: '/lists',
      name: 'lists',
      beforeEnter: canonicalListRedirect,
      component: ListsView,
    },
    // Readable address of a list: the slug of each level, or its id.
    {
      path: '/spaces/:segments+',
      name: 'list',
      component: ListsView,
    },
    // Stable address of an item, by its public number: opens it in its list.
    {
      path: '/items/:publicId',
      name: 'item-by-public-id',
      component: () => import('@/views/ItemByPublicIdView.vue'),
    },
    {
      path: '/archive',
      name: 'archive',
      component: () => import('@/views/ArchivedWorkspaceView.vue'),
    },
    {
      path: '/dashboards',
      name: 'dashboards',
      component: () => import('@/views/ProductivityDashboardView.vue'),
    },

    {
      path: '/notifications',
      name: 'notifications',
      component: () => import('@/views/NotificationsView.vue'),
    },
    {
      path: '/settings',
      name: 'settings',
      component: () => import('@/views/SettingsView.vue'),
    },
    {
      path: '/settings/account',
      name: 'settings-account',
      component: () => import('@/views/AccountView.vue'),
    },
    {
      path: '/settings/automations',
      name: 'settings-automations',
      component: () => import('@/views/WorkflowsView.vue'),
    },
    {
      path: '/settings/connectors',
      name: 'settings-connectors',
      beforeEnter: legacyGitHubReturn,
      component: () => import('@/views/connectors/ConnectorsListView.vue'),
    },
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
          path: 'log',
          name: 'app-github-log',
          component: () => import('@/views/GitHubWebhookJournalView.vue'),
        },
        {
          path: 'connector',
          name: 'app-github-connector',
          component: () => import('@/views/connectors/GitHubConnectorView.vue'),
        },
      ],
    },
    {
      path: '/apps/calendar',
      name: 'app-calendar',
      component: () => import('@/views/apps/CalendarAppView.vue'),
    },
    {
      path: '/settings/types',
      name: 'settings-types',
      component: () => import('@/views/TaskTypesView.vue'),
    },
    {
      path: '/settings/members',
      name: 'settings-members',
      component: () => import('@/views/UsersView.vue'),
    },
    {
      path: '/settings/applications',
      name: 'settings-applications',
      component: () => import('@/views/OIDCApplicationsView.vue'),
    },
    {
      path: '/settings/templates',
      name: 'settings-templates',
      component: () => import('@/views/ItemTemplatesView.vue'),
    },
    // Showcase of the design system components: development only.
    ...(import.meta.env.DEV
      ? [
          {
            path: '/design-system',
            name: 'design-system',
            component: () => import('@/views/DesignSystemView.vue'),
          },
        ]
      : []),

    ...legacyRoutes,
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
})
export default router
