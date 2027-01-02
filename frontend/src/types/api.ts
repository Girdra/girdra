import type { AttachmentOwnerType } from './technical'

/** Role of a person: the owner, or an invited member. */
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
  /** Google profile picture, read from the OIDC token on each sign-in. */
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

/** Level of the tree opened by a share; the rights go down below this level. */
export type AccessLevel = 'space' | 'folder' | 'list' | 'item' | 'view'

/** Right of a member on what is shared with them. */
export type AccessPermission = 'read' | 'edit'

export interface AccessGrant {
  id: string
  memberId: string
  level: AccessLevel
  resourceId: string
  permission: AccessPermission
  grantedBy?: string
  /** True when the share is on a resource above (space, folder, list, parent). */
  inherited: boolean
  /** Name of the resource that carries the share. */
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
  mailError?: ApiErrorBody
  /** Link to pass on: password choice, or a simple sign-in page without an expiry date. */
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

/** Sign-in methods offered by the instance. */
export interface SignInMethods {
  password: boolean
  passkey: boolean
  oidc: { enabled: boolean; name?: string }
  /** An email can be sent for a forgotten password. */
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
  code?: string
  params?: Record<string, string | number>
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
  /** Absent for a session older than roles: handled like the owner. */
  role?: HouseholdRole
  /** Member record of the person; absent for the owner. */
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
  errorDetail?: ApiErrorBody
}
export interface RuntimeSettings {
  /** OIDC issuer; empty for Google. The `google…` fields apply to any provider. */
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
  /** The merge of a pull request triggers the rule instead of workflows; the branch is then its target. */
  onMerge?: boolean
  branch?: string
  sourceStatusIds: string[]
  targetStatusId: string
  /** Rule that is kept but never applied. */
  paused?: boolean
}
/** Last event received from GitHub for a repository; `error` if its processing failed. */
export interface GitHubLastEvent {
  event: string
  status: string
  receivedAt: string
  error?: string
  errorDetail?: ApiErrorBody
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
  statusMappingErrorDetail?: ApiErrorBody
  workflowRuleError?: string
  workflowRuleErrorDetail?: ApiErrorBody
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
  lastErrorDetail?: ApiErrorBody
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
/** Finished jobs and steps of a current run: GitHub does not give a percentage. */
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
  /**
   * Date estimated from the interval between the last scheduled runs, since the workflow cannot be
   * read.
   */
  estimated: boolean
}
/** Summary of the Actions of a repository for the linked list. */
export interface GitHubPermissionGap {
  name: string
  required: string
  current?: string
}
/** Gap between the GitHub App (and its installation) and the Girdra manifest. */
export interface GitHubAppGrant {
  checkable: boolean
  upToDate: boolean
  reason?: string
  reasonDetail?: ApiErrorBody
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
  /** `local`: runs recorded by Girdra; `webhooks`: raw log, GitHub not read yet. */
  source: 'local' | 'webhooks'
  syncedAt?: string
  workflowId?: number
  workflows: GitHubWorkflow[]
  current?: GitHubActionRun
  progress?: GitHubRunProgress
  latest?: GitHubActionRun
  next?: GitHubNextRun
  warning?: string
  warningDetail?: ApiErrorBody
}
export interface GitHubSyncError extends ApiErrorBody {
  id: string
  repository?: string
  message: string
  occurredAt: string
}
/** GitHub sync started in the background, followed through its status. */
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
  /** GitHub Actions runs read again during a reconciliation. */
  actionRuns?: number
  errors: Array<{ repository?: string } & ApiErrorBody & { message: string }>
}
export interface ApiErrorBody {
  code?: string
  message?: string
  detail?: string
  params?: Record<string, string | number>
  reason?: { message?: string }
}

export interface UpdateRequest {
  version: string
  status: 'requested' | 'running' | 'done' | 'failed'
  message: string
  requestedBy: string
  requestedAt: string
  updatedAt: string
}

export interface UpdateStatus {
  enabled: boolean
  current: string
  latest: string
  releaseUrl: string
  updateAvailable: boolean
  checkFailed: boolean
  agentConfigured: boolean
  agentSeenAt?: string
  request?: UpdateRequest
}

export interface PortalPublication {
  kind: 'space' | 'folder' | 'list'
  id: string
  published: boolean
  statusIds: string[]
  itemTypes: string[]
  itemPrefixes: string[]
  fieldIds: string[]
  showDescription: boolean
  showClosed: boolean
  acceptRequests: boolean
  acceptComments: boolean
  /** Plain https address of the code of conduct and moderation rules. */
  rulesUrl?: string
  /** Saved views of the lists that the portal offers as tabs. */
  viewIds: string[]
  updatedAt: string
}

export interface PublicStatus {
  id: string
  name: string
  color?: string
  group?: string
}

export interface PublicList {
  id: string
  name: string
  description?: string
  icon?: string
  color?: string
  statuses: PublicStatus[]
  types: string[]
  acceptsRequests: boolean
  acceptsComments: boolean
  rulesUrl?: string
  /** Views that the owner shares on the list; the filters stay on the server. */
  views: PublicView[]
}

export interface PublicView {
  id: string
  name: string
  kind: 'list' | 'table' | 'board'
  showEmptyColumns: boolean
  columns: { field: string; label?: string }[]
}

/** A request as its author sees it on the portal. */
export interface MyPortalRequest {
  id: string
  title: string
  state: 'pending' | 'accepted' | 'rejected' | 'merged'
  status?: string
  publicId?: string
  reason?: string
  createdAt: string
}

export interface PortalRequestInput {
  title: string
  description: string
  contact: string
  /** Hidden field: a person never fills it. */
  website: string
  /** Answer of the anti-spam challenge, when the portal uses one. */
  captchaToken?: string
}

/** A request that waits for the owner's decision. */
export interface PortalRequestQueueItem {
  id: string
  itemId: string
  listName: string
  title: string
  description: string
  visitorLogin: string
  contact?: string
  createdAt: string
}

/** A comment of the public thread. A comment of the team has no login. */
export interface PublicComment {
  id: string
  parentId?: string
  body: string
  login?: string
  avatarUrl?: string
  team: boolean
  edited: boolean
  createdAt: string
}

export interface PublicItemPage {
  items: PublicItem[]
  total: number
  nextCursor?: string
}

export interface PublicItem {
  id: string
  publicId: string
  listId: string
  type: string
  title: string
  description?: string
  status: PublicStatus
  fields: { id: string; name: string; type: string; value: string }[]
  createdAt: string
  updatedAt: string
  /** Counted from the votes of visitors; nobody can set it. */
  votes: number
  voted: boolean
}

/** The votes of one item after a vote or its withdrawal. */
export interface PortalVoteState {
  votes: number
  voted: boolean
}

/** One emoji on an item or on a comment of its thread. */
export interface PortalReaction {
  targetId: string
  emoji: string
  count: number
  mine: boolean
}

export interface PortalReactions {
  allowed: string[]
  reactions: PortalReaction[]
}

/** Vote totals of every voted item, by item id. Read-only. */
export interface PortalVoteTotals {
  votes: Record<string, number>
}

/** Who the portal shows for the current browser: only a GitHub login and avatar. */
export interface PortalVisitor {
  id: string
  login: string
  avatarUrl: string
}

export interface PortalSession {
  signInAvailable: boolean
  visitor: PortalVisitor | null
  /** Public key of the anti-spam challenge, when the portal uses one. */
  turnstileSiteKey?: string
}

/** A visitor as the owner sees it. */
export interface PortalVisitorAdmin extends PortalVisitor {
  blocked: boolean
  createdAt: string
  lastSeenAt: string
}

export interface PortalHost {
  name: string
  createdAt: string
}
