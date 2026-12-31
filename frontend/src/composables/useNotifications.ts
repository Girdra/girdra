import { computed, readonly, ref, watch } from 'vue'
import { api, ApiError } from '@/lib/api'
import type {
  InboxPreferences,
  InboxTab,
  GirdraNotification,
  NotificationSubscription,
  WebPushSubscriptionInput,
} from '@/types/api'

const notifications = ref<GirdraNotification[]>([])
const subscriptions = ref<NotificationSubscription[]>([])
const loading = ref(false)
const error = ref('')

const vapidPublicKey = ref('')
const preferencesKey = 'girdra.inbox.preferences.v1'
const defaultPreferences: InboxPreferences = {
  showAll: true,
  sort: 'newest',
  groupBy: 'date',
  openMode: 'inline',
}
function loadPreferences(): InboxPreferences {
  try {
    const stored = localStorage.getItem(preferencesKey)
    return stored ? { ...defaultPreferences, ...JSON.parse(stored) } : defaultPreferences
  } catch {
    return defaultPreferences
  }
}
const inboxPreferences = ref<InboxPreferences>(loadPreferences())
watch(
  inboxPreferences,
  (value) => {
    localStorage.setItem(preferencesKey, JSON.stringify(value))
  },
  { deep: true },
)

function base64UrlToBytes(value: string) {
  const padding = '='.repeat((4 - (value.length % 4)) % 4)
  const base64 = (value + padding).replace(/-/g, '+').replace(/_/g, '/')
  return Uint8Array.from(atob(base64), (character) => character.charCodeAt(0))
}

function subscriptionPayload(subscription: PushSubscription): WebPushSubscriptionInput {
  const json = subscription.toJSON()
  if (!json.endpoint || !json.keys?.p256dh || !json.keys.auth)
    throw new Error('Le navigateur a fourni une souscription Web Push incomplète.')
  return {
    channel: 'web_push',
    endpoint: json.endpoint,
    expirationTime: json.expirationTime ? new Date(json.expirationTime).toISOString() : null,
    keys: { p256dh: json.keys.p256dh, auth: json.keys.auth },
    userAgent: navigator.userAgent,
  }
}

export function useNotifications() {
  const unreadCount = computed(() => notifications.value.filter(({ readAt }) => !readAt).length)

  async function load() {
    loading.value = true
    error.value = ''
    try {
      ;[notifications.value, subscriptions.value] = await Promise.all([
        api.notifications(),
        api.notificationSubscriptions(),
      ])
    } catch (cause) {
      error.value = cause instanceof Error ? cause.message : 'Chargement impossible.'
    } finally {
      loading.value = false
    }
  }

  async function loadInbox(tab: InboxTab) {
    loading.value = true
    error.value = ''
    try {
      notifications.value = await api.inboxNotifications(tab)
    } catch (cause) {
      error.value = cause instanceof Error ? cause.message : 'Chargement impossible.'
    } finally {
      loading.value = false
    }
  }

  async function loadSubscriptions() {
    try {
      subscriptions.value = await api.notificationSubscriptions()
    } catch (cause) {
      error.value = cause instanceof Error ? cause.message : 'Chargement impossible.'
    }
  }

  function saveInboxPreferences(value: InboxPreferences) {
    inboxPreferences.value = { ...value }
    localStorage.setItem(preferencesKey, JSON.stringify(inboxPreferences.value))
  }

  async function setRead(notification: GirdraNotification, read: boolean) {
    try {
      if (read) await api.markNotificationRead(notification.id)
      else await api.markNotificationUnread(notification.id)
      const index = notifications.value.findIndex(({ id }) => id === notification.id)
      if (index >= 0) {
        const updated = { ...notification }
        if (read) updated.readAt = new Date().toISOString()
        else delete updated.readAt
        notifications.value[index] = updated
      }
    } catch (cause) {
      error.value = cause instanceof Error ? cause.message : 'Action impossible.'
    }
  }

  async function snooze(notification: GirdraNotification, until: string) {
    try {
      await api.snoozeNotification(notification.id, until)
      notifications.value = notifications.value.map((value) =>
        value.id === notification.id ? { ...value, snoozedUntil: until } : value,
      )
    } catch (cause) {
      error.value = cause instanceof Error ? cause.message : 'Action impossible.'
    }
  }

  async function archive(notification: GirdraNotification) {
    try {
      await api.archiveNotification(notification.id)
      notifications.value = notifications.value.filter((value) => value.id !== notification.id)
    } catch (cause) {
      error.value = cause instanceof Error ? cause.message : 'Action impossible.'
    }
  }

  async function restore(notification: GirdraNotification) {
    try {
      await api.restoreNotification(notification.id)
      notifications.value = notifications.value.filter((value) => value.id !== notification.id)
    } catch (cause) {
      error.value = cause instanceof Error ? cause.message : 'Action impossible.'
    }
  }

  async function markRead(notification: GirdraNotification) {
    if (notification.readAt) return
    try {
      await api.markNotificationRead(notification.id)
      const index = notifications.value.findIndex(({ id }) => id === notification.id)
      if (index >= 0)
        notifications.value[index] = { ...notification, readAt: new Date().toISOString() }
    } catch (cause) {
      error.value = cause instanceof Error ? cause.message : 'Action impossible.'
    }
  }

  async function testNotification() {
    try {
      const created = await api.testNotification()
      notifications.value = [created, ...notifications.value]
      return true
    } catch (cause) {
      await load()
      error.value = cause instanceof Error ? cause.message : 'Test impossible.'
      return false
    }
  }

  async function markAllRead() {
    try {
      const updated = await api.markAllNotificationsRead()
      notifications.value =
        updated ??
        notifications.value.map((notification) => ({
          ...notification,
          readAt: notification.readAt ?? new Date().toISOString(),
        }))
    } catch (cause) {
      error.value = cause instanceof Error ? cause.message : 'Action impossible.'
    }
  }

  async function enablePush() {
    error.value = ''
    if (
      !('Notification' in window) ||
      !('serviceWorker' in navigator) ||
      !('PushManager' in window)
    ) {
      error.value = 'Les notifications Web Push ne sont pas prises en charge par ce navigateur.'
      return false
    }
    try {
      const config = await api.webPushConfiguration()
      if (!config.enabled) {
        error.value = 'Les notifications Web Push ne sont pas activées par la configuration Girdra.'
        return false
      }
      vapidPublicKey.value = config.publicKey
    } catch (cause) {
      error.value = cause instanceof Error ? cause.message : 'Configuration Web Push inaccessible.'
      return false
    }
    if (!vapidPublicKey.value) {
      error.value = 'La clé publique Web Push n’est pas configurée.'
      return false
    }
    const permission = await Notification.requestPermission()
    if (permission !== 'granted') {
      error.value = 'L’autorisation des notifications a été refusée.'
      return false
    }
    try {
      const registration = await navigator.serviceWorker.ready
      const existing = await registration.pushManager.getSubscription()
      const subscription =
        existing ??
        (await registration.pushManager.subscribe({
          userVisibleOnly: true,
          applicationServerKey: base64UrlToBytes(vapidPublicKey.value),
        }))
      const saved = await api.createNotificationSubscription(subscriptionPayload(subscription))
      if (saved) {
        subscriptions.value = [
          ...subscriptions.value.filter(
            ({ id }) => id !== saved.id && saved.endpoint !== subscription.endpoint,
          ),
          saved,
        ]
      } else {
        subscriptions.value = await api.notificationSubscriptions()
      }
      return true
    } catch (cause) {
      if (cause instanceof ApiError && cause.status === 401) error.value = 'Connexion requise.'
      else error.value = cause instanceof Error ? cause.message : 'Activation impossible.'
      return false
    }
  }

  async function revokePush(id: string) {
    try {
      await api.revokeNotificationSubscription(id)
      subscriptions.value = subscriptions.value.filter((subscription) => subscription.id !== id)
    } catch (cause) {
      error.value = cause instanceof Error ? cause.message : 'Révocation impossible.'
    }
  }

  return {
    notifications: readonly(notifications),
    subscriptions: readonly(subscriptions),
    unreadCount,
    loading: readonly(loading),
    error: readonly(error),
    clearError: () => {
      error.value = ''
    },
    load,
    markRead,
    loadInbox,
    loadSubscriptions,
    inboxPreferences: readonly(inboxPreferences),
    saveInboxPreferences,
    setRead,
    snooze,
    archive,
    restore,
    testNotification,
    markAllRead,
    enablePush,
    revokePush,
  }
}
