import type { AttachmentOwnerType } from './technical'

/** Rôle d'une personne dans le foyer : le propriétaire, ou un membre invité. */
export type HouseholdRole = 'owner' | 'admin' | 'member' | 'reader'

export interface AuthSession {
  authenticated: boolean
  email?: string
  name?: string
  picture?: string
  role?: HouseholdRole
  memberId?: string
}

export interface HouseholdMember {
  id: string
  email: string
  name: string
  /** Photo de profil Google, lue dans le token OIDC à chaque connexion. */
  picture?: string
  role: HouseholdRole
  apps?: readonly string[]
  applicationRoleOverrides?: Readonly<Record<string, string>>
  resolvedApplicationRoles?: Readonly<
    Record<string, { role: string; origin: 'override' | 'mapping' | 'none' }>
  >
  status: 'invited' | 'active'
  invitedBy?: string
  invitedAt: string
  acceptedAt?: string
  lastLoginAt?: string
  version: number
  archivedAt?: string
}

export interface HouseholdInviteInput {
  email: string
  role: Exclude<HouseholdRole, 'owner'>
}

/** Niveau de l'arborescence qu'un partage ouvre ; les droits descendent sous ce niveau. */
export type AccessLevel = 'space' | 'folder' | 'list' | 'item' | 'view'

/** Droit d'un membre sur ce qui lui est partagé. */
export type AccessPermission = 'read' | 'edit'

export interface AccessGrant {
  id: string
  memberId: string
  level: AccessLevel
  resourceId: string
  permission: AccessPermission
  grantedBy?: string
  /** Vrai quand le partage porte sur une ressource au-dessus (espace, dossier, liste, parent). */
  inherited: boolean
  /** Nom de la ressource qui porte le partage. */
  sourceName?: string
  version: number
  archivedAt?: string
  createdAt: string
  updatedAt: string
}

export interface HouseholdInviteResult {
  member: HouseholdMember
  mailSent: boolean
  mailDetail?: string
  /** Lien à transmettre : choix du mot de passe, ou simple page de connexion sans échéance. */
  link: string
  linkExpiresAt?: string
}

/** First installation: owner account and address of the instance. */
export interface SetupInput {
  code: string
  email: string
  password: string
  publicAddress: string
  /** Adds example items to the first list. */
  sampleData: boolean
}

/** Moyens de connexion proposés par l'instance. */
export interface SignInMethods {
  password: boolean
  passkey: boolean
  oidc: { enabled: boolean; name?: string }
  /** Un e-mail peut être envoyé pour un mot de passe oublié. */
  passwordRecovery: boolean
}

export interface LoginResult {
  authenticated?: boolean
  redirectTo?: string
}

export interface PasswordLink {
  email: string
  purpose: 'invitation' | 'recovery'
  expiresAt: string
}

export interface AccessTokenResponse {
  accessToken?: string
  expiresIn?: number
}

export type NotificationSeverity = 'info' | 'success' | 'warning' | 'error'

export interface GirdraNotification {
  id: string
  type: string
  severity: NotificationSeverity
  title: string
  body: string
  route?: string
  payload?: Record<string, string>
  createdAt: string
  readAt?: string
  archivedAt?: string
  snoozedUntil?: string
  itemId?: string
  workspaceId?: string
  context?: Record<string, string>
  category?: string
}

export type InboxTab = 'primary' | 'other' | 'later' | 'cleared' | 'all'
export interface InboxPreferences {
  showAll: boolean
  sort: 'newest' | 'oldest'
  groupBy: 'date' | 'context' | 'none'
  openMode: 'inline' | 'fullscreen'
}

export interface WebPushKeys {
  p256dh: string
  auth: string
}

export interface WebPushConfiguration {
  enabled: boolean
  publicKey: string
}

export interface WebPushSubscriptionInput {
  channel: 'web_push'
  endpoint: string
  expirationTime: string | null
  keys: WebPushKeys
  userAgent?: string
}

export interface NotificationSubscription {
  id: string
  channel: 'web_push'
  endpoint: string
  expirationTime?: string
  userAgent?: string
  createdAt: string
  lastSeenAt: string
  revokedAt?: string
}
export interface User {
  email: string
  name: string
  picture?: string
  /** Absent pour une session antérieure aux rôles : traité comme le propriétaire. */
  role?: HouseholdRole
  /** Fiche de membre de la personne ; absente pour le propriétaire. */
  memberId?: string
}
export interface TimestampedResource {
  createdAt: string
  updatedAt: string
  archivedAt?: string
  version: number
}

export interface Option extends TimestampedResource {
  id: string
  type: string
  label: string
  order: number
  active: boolean
}
export interface OptionCreateInput {
  type: string
  label: string
  order: number
}
export interface OptionUpdateInput extends OptionCreateInput {
  version: number
}

export interface PriceItem {
  id: string
  label: string
  amount: number
}
export interface Quote extends TimestampedResource {
  id: string
  name: string
  statusId: string
  advantages: string
  disadvantages: string
  priceItems: PriceItem[]
  total: number
}
export interface AttachmentOwner {
  ownerType: AttachmentOwnerType
  itemId?: string
}
export interface Attachment extends TimestampedResource, AttachmentOwner {
  id: string
  originalFilename: string
  contentType: string
  sizeBytes: number
  sha256: string
}

export interface DashboardCategory {
  categoryId: string
  count: number
  estimated: number
  actual: number
}
export interface Dashboard {
  estimatedBudget: number
  actualBudget: number
  budgetVariance: number
  quoteTotal: number
  completed: number
  total: number
  progressPercent: number
  priorityRemaining: number
  byCategory: DashboardCategory[]
}
export interface RuntimeRefreshStatus {
  lastAttemptAt?: string
  lastSuccessAt?: string
  error?: string
}
export interface RuntimeSettings {
  /** Émetteur OIDC ; vide pour Google. Les champs `google…` valent pour tout fournisseur. */
  oidcIssuer?: string
  googleClientId: string
  googleClientSecretConfigured: boolean
  googleRedirectUrl: string
  allowedGoogleEmail: string
  sessionSecretConfigured: boolean
  appDomain: string
  authDisabled: boolean
  mcpEnabled: boolean
  mcpPublicBaseUrl: string
  mcpAllowedOrigins: string[]
  mcpAccessTokenTtlSeconds: number
  mcpCodeTtlSeconds: number
  mcpRefreshTokenTtlSeconds: number
  mcpSessionTimeoutSeconds: number
  localStorageWritable?: boolean
  objectStorageEnabled: boolean
  objectStorageEndpoint: string
  objectStorageRegion: string
  objectStorageBucket: string
  objectStoragePrefix: string
  objectStorageAccessKeyId: string
  objectStorageSecretConfigured: boolean
  objectStorageUsePathStyle: boolean
  connectorEncryptionSecretConfigured?: boolean

  webPushEnabled?: boolean
  webPushSubject?: string
  webPushPublicKey?: string
  webPushPrivateKeyConfigured?: boolean
  migrationAlertsEnabled?: boolean
  smtpHost?: string
  smtpPort?: number
  smtpUseTls?: boolean
  smtpUseStartTls?: boolean
  smtpUsername?: string
  smtpPasswordConfigured?: boolean
  smtpFrom?: string
  migrationAlertRecipients?: string[]
  version: number
  activeVersion: number
  updatedAt: string
  refresh: RuntimeRefreshStatus
}
export interface SecretUpdate {
  mode: 'keep' | 'replace'
  value?: string
}
export interface RuntimeSettingsUpdate {
  oidcIssuer?: string
  googleClientId: string
  googleClientSecret: SecretUpdate
  googleRedirectUrl: string
  allowedGoogleEmail: string
  sessionSecret: SecretUpdate
  appDomain: string
  authDisabled: boolean
  mcpEnabled: boolean
  mcpPublicBaseUrl: string
  mcpAllowedOrigins: string[]
  mcpAccessTokenTtlSeconds: number
  mcpCodeTtlSeconds: number
  mcpRefreshTokenTtlSeconds: number
  mcpSessionTimeoutSeconds: number
  objectStorageEnabled: boolean
  objectStorageEndpoint: string
  objectStorageRegion: string
  objectStorageBucket: string
  objectStoragePrefix: string
  objectStorageAccessKeyId: string
  objectStorageSecretKey: SecretUpdate
  objectStorageUsePathStyle: boolean
  connectorEncryptionSecret?: SecretUpdate

  webPushEnabled?: boolean
  webPushSubject?: string
  webPushPublicKey?: string
  webPushPrivateKey?: SecretUpdate
  migrationAlertsEnabled?: boolean
  smtpHost?: string
  smtpPort?: number
  smtpUseTls?: boolean
  smtpUseStartTls?: boolean
  smtpUsername?: string
  smtpPassword?: SecretUpdate
  smtpFrom?: string
  migrationAlertRecipients?: string[]
  version: number
}
export type ConnectorScope = 'user' | 'workspace'
export type ConnectorStatus = 'pending' | 'active' | 'error' | 'revoked'
export interface Connector {
  id: string
  ownerId: string
  workspaceId?: string
  type: string
  provider: string
  scope: ConnectorScope
  status: ConnectorStatus
  config: Record<string, string>
  credentialsConfigured: string[]
  version: number
  archivedAt?: string
  createdAt: string
  updatedAt: string
}
export interface GitHubConnectorInstallation {
  id: number
  login: string
}
export interface GitHubConnectorRepository {
  id: number
  nodeId: string
  fullName: string
  private: boolean
}
export interface GitHubWorkflowOption {
  id: number
  name: string
  path?: string
  state?: string
  url?: string
}
export interface GitHubWorkflowStatusRule {
  workflowIds: number[]
  branch?: string
  sourceStatusIds: string[]
  targetStatusId: string
  /** Règle conservée mais jamais appliquée. */
  paused?: boolean
}
/** Dernier événement reçu de GitHub pour un dépôt ; `error` si son traitement a échoué. */
export interface GitHubLastEvent {
  event: string
  status: string
  receivedAt: string
  error?: string
}
export interface GitHubListMapping {
  repository: string
  listId?: string
  listName?: string
  openStatusId?: string
  openStatusName?: string
  closedStatusId?: string
  closedStatusName?: string
  statusMappingError?: string
  workflowRuleError?: string
  workflows: GitHubWorkflowOption[]
  workflowRules: GitHubWorkflowStatusRule[]
  lastEvent?: GitHubLastEvent
}
export interface GitHubListChoice {
  id: string
  name: string
  spaceId?: string
  pullRequestClosingStatusId?: string
  statuses: Array<{ id: string; name: string; group: string }>
}
export interface GitHubListMappings {
  version: number
  mappings: GitHubListMapping[]
  lists: GitHubListChoice[]
}
export interface GitHubPullRequest {
  id: string
  workspaceId: string
  connectorId: string
  repository: string
  number: number
  nodeId: string
  title: string
  body: string
  url: string
  state: string
  draft: boolean
  merged: boolean
  author: string
  baseRef: string
  headRef: string
  reviewState: string
  checksState: string
  createdAt: string
  updatedAt: string
  closedAt?: string
  mergedAt?: string
  issueLinkIds: string[]
  issueLinks: GitHubIssueLinkSummary[]
}
export interface GitHubIssueLinkSummary {
  id: string
  itemId: string
  listId?: string
  issueNumber: number
  title: string
  url: string
  state: string
  stateReason?: string
  sourceCreatedAt?: string
  sourceUpdatedAt?: string
  sourceClosedAt?: string
  author?: string
  assignees?: string[]
  labels?: string[]
  milestone?: string
}
export interface GitHubWebhookEvent {
  deliveryId: string
  event: string
  repository: string
  status: string
  attempts: number
  lastError?: string
  receivedAt: string
  processedAt?: string
}
export interface GitHubActionRun {
  id: number
  workflowId?: number
  repository: string
  name: string
  runNumber: number
  attempt: number
  event: string
  branch: string
  status: string
  conclusion?: string
  url: string
  actor: string
  createdAt?: string
  updatedAt?: string
  startedAt?: string
  headSha: string
}
export interface GitHubWorkflow {
  id: number
  name: string
  path?: string
  state?: string
  url?: string
}
/** Jobs et étapes terminés d'un run en cours : GitHub ne donne pas de pourcentage. */
export interface GitHubRunProgress {
  completedJobs: number
  totalJobs: number
  completedSteps: number
  totalSteps: number
  currentJob?: string
  currentStep?: string
}
export interface GitHubNextRun {
  at: string
  cron?: string
  workflowId?: number
  workflowName?: string
  /** Date déduite de l'intervalle des derniers runs programmés, faute de lire le workflow. */
  estimated: boolean
}
/** Résumé des Actions d'un dépôt pour la liste reliée. */
export interface GitHubPermissionGap {
  name: string
  required: string
  current?: string
}
/** Écart entre l’App GitHub (et son installation) et le manifeste Girdra. */
export interface GitHubAppGrant {
  checkable: boolean
  upToDate: boolean
  reason?: string
  manifestVersion: string
  appPermissions: GitHubPermissionGap[]
  appEvents: string[]
  installationPermissions: GitHubPermissionGap[]
  installationEvents: string[]
  appSettingsUrl?: string
  installationSettingsUrl?: string
}
export interface GitHubActionsOverview {
  repository: string
  /** `local` : runs enregistrés par Girdra ; `webhooks` : journal brut, GitHub pas encore lu. */
  source: 'local' | 'webhooks'
  syncedAt?: string
  workflowId?: number
  workflows: GitHubWorkflow[]
  current?: GitHubActionRun
  progress?: GitHubRunProgress
  latest?: GitHubActionRun
  next?: GitHubNextRun
  warning?: string
}
export interface GitHubSyncError {
  id: string
  repository?: string
  message: string
  occurredAt: string
}
/** Synchronisation GitHub lancée en arrière-plan, suivie par son statut. */
export interface GitHubSyncRun {
  kind?: 'issues' | 'reconcile'
  repository?: string
  status: 'idle' | 'running' | 'succeeded' | 'partial' | 'failed'
  startedAt?: string
  finishedAt?: string
  issuesCreated: number
  issuesUpdated: number
  issuesSkipped: number
  pullRequests: number
  pullRequestsSkipped: number
  /** Exécutions GitHub Actions relues pendant une réconciliation. */
  actionRuns?: number
  errors: { repository?: string; message: string }[]
}
export interface ApiErrorBody {
  message?: string
  detail?: string
}
