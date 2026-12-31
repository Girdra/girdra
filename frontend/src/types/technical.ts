/**
 * Immutable wire/storage contracts.
 *
 * These are not the option référentiel: categories and workflow statuses
 * are administered through the API and therefore remain plain identifiers.
 */
export const ATTACHMENT_OWNER_TYPES = ['item'] as const
export type AttachmentOwnerType = (typeof ATTACHMENT_OWNER_TYPES)[number]
