/** Teintes de la palette d'étiquettes (voir `--color-label-*` dans style.css). */
export type Tone =
  'brand' | 'blue' | 'cyan' | 'green' | 'amber' | 'orange' | 'red' | 'pink' | 'slate'

export const TONES: Tone[] = [
  'brand',
  'blue',
  'cyan',
  'green',
  'amber',
  'orange',
  'red',
  'pink',
  'slate',
]

// Les classes sont écrites en entier : Tailwind ne détecte pas les noms construits.
/** Fond doux et texte lisible (contraste AA vérifié par designTokens.test.ts). */
export const SOFT_TONE: Record<Tone, string> = {
  brand: 'bg-tag-brand text-tag-brand-fg',
  blue: 'bg-tag-blue text-tag-blue-fg',
  cyan: 'bg-tag-cyan text-tag-cyan-fg',
  green: 'bg-tag-green text-tag-green-fg',
  amber: 'bg-tag-amber text-tag-amber-fg',
  orange: 'bg-tag-orange text-tag-orange-fg',
  red: 'bg-tag-red text-tag-red-fg',
  pink: 'bg-tag-pink text-tag-pink-fg',
  slate: 'bg-tag-slate text-tag-slate-fg',
}

/** Aplat plein, pour les pastilles et les points (jamais le seul porteur d'information). */
export const SOLID_TONE: Record<Tone, string> = {
  brand: 'bg-tag-brand-solid',
  blue: 'bg-tag-blue-solid',
  cyan: 'bg-tag-cyan-solid',
  green: 'bg-tag-green-solid',
  amber: 'bg-tag-amber-solid',
  orange: 'bg-tag-orange-solid',
  red: 'bg-tag-red-solid',
  pink: 'bg-tag-pink-solid',
  slate: 'bg-tag-slate-solid',
}

/** Texte et icône dans la teinte, sur fond neutre. */
export const TEXT_TONE: Record<Tone, string> = {
  brand: 'text-tag-brand-fg',
  blue: 'text-tag-blue-fg',
  cyan: 'text-tag-cyan-fg',
  green: 'text-tag-green-fg',
  amber: 'text-tag-amber-fg',
  orange: 'text-tag-orange-fg',
  red: 'text-tag-red-fg',
  pink: 'text-tag-pink-fg',
  slate: 'text-tag-slate-fg',
}

/** Noms de couleur déjà enregistrés par les statuts (voir `STATUS_COLORS`). */
const LEGACY_NAMES: Record<string, Tone> = {
  gray: 'slate',
  yellow: 'amber',
  purple: 'brand',
}

/** Teinte d'une couleur enregistrée : nom de teinte ou ancien nom de palette ; `undefined` sinon (valeur hexadécimale ou vide). */
export function toneOf(value?: string): Tone | undefined {
  if (!value) return undefined
  const name = value.toLowerCase()
  if ((TONES as string[]).includes(name)) return name as Tone
  return LEGACY_NAMES[name]
}
