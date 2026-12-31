/**
 * Segments lisibles des adresses (espace, dossier, liste). Un nœud sans slug garde son
 * identifiant dans l'adresse ; les règles reflètent la validation du serveur.
 */
export const MAX_SLUG_LENGTH = 60

const SLUG_PATTERN = /^[a-z0-9]+(?:-[a-z0-9]+)*$/
const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/

/** Propose un slug à partir d'un nom : « Achats & devis 2026 » → « achats-devis-2026 ». */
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

/** Ajoute un suffixe numérique (`-2`, `-3`…) tant que le slug est pris à ce niveau. */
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

/** Message d'erreur d'un slug saisi, ou chaîne vide s'il est valable (vide = identifiant). */
export function slugError(value: string): string {
  if (!value) return ''
  if (value.length > MAX_SLUG_LENGTH) return `${MAX_SLUG_LENGTH} caractères maximum.`
  if (!SLUG_PATTERN.test(value))
    return 'Lettres minuscules sans accent, chiffres et tirets uniquement.'
  if (UUID_PATTERN.test(value)) return 'L’adresse ne peut pas ressembler à un identifiant.'
  return ''
}

/** Segment d'adresse d'un nœud : son slug, à défaut son identifiant. */
export const segmentOf = (node: { id: string; slug?: string }) => node.slug || node.id

/** Un segment désigne un nœud par son slug ou, à défaut, par son identifiant. */
export function findBySegment<T extends { id: string; slug?: string }>(
  nodes: T[],
  segment: string,
): T | undefined {
  return nodes.find((node) => node.slug === segment) ?? nodes.find((node) => node.id === segment)
}
