import { t } from '@/i18n'

/**
 * Readable segments of the addresses (space, folder, list). A node without a slug keeps its id in
 * the address; the rules mirror the validation of the server.
 */
export const MAX_SLUG_LENGTH = 60

const SLUG_PATTERN = /^[a-z0-9]+(?:-[a-z0-9]+)*$/
const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/

/** Suggests a slug from a name: “Purchases & quotes 2026” → “purchases-quotes-2026”. */
export function proposeSlug(name: string): string {
  const base = name
    .normalize('NFD')
    .replace(/[̀-ͯ]/g, '')
    .toLowerCase()
    .replace(/œ/g, 'oe')
    .replace(/æ/g, 'ae')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
  if (base.length <= MAX_SLUG_LENGTH) return base
  const cut = base.slice(0, MAX_SLUG_LENGTH)
  const boundary = cut.lastIndexOf('-')
  return (boundary > 0 ? cut.slice(0, boundary) : cut).replace(/-+$/, '')
}

/** Adds a numeric suffix (`-2`, `-3`…) as long as the slug is taken at this level. */
export function uniqueSlug(base: string, taken: Iterable<string>): string {
  if (!base) return ''
  const used = new Set(taken)
  if (!used.has(base)) return base
  for (let index = 2; ; index++) {
    const suffix = `-${index}`
    const candidate = `${base.slice(0, MAX_SLUG_LENGTH - suffix.length).replace(/-+$/, '')}${suffix}`
    if (!used.has(candidate)) return candidate
  }
}

/** Error message for a typed slug, or an empty string if it is valid (empty = id). */
export function slugError(value: string): string {
  if (!value) return ''
  if (value.length > MAX_SLUG_LENGTH) return t('hierarchy.slugTooLong', { number: MAX_SLUG_LENGTH })
  if (!SLUG_PATTERN.test(value)) return t('hierarchy.slugInvalid')
  if (UUID_PATTERN.test(value)) return t('hierarchy.slugLooksLikeId')
  return ''
}

/** Address segment of a node: its slug, otherwise its id. */
export const segmentOf = (node: { id: string; slug?: string }) => node.slug || node.id

/** A segment names a node by its slug or, failing that, by its id. */
export function findBySegment<T extends { id: string; slug?: string }>(
  nodes: T[],
  segment: string,
): T | undefined {
  return nodes.find((node) => node.slug === segment) ?? nodes.find((node) => node.id === segment)
}
