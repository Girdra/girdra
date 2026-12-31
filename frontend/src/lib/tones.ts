/** Tones of the label palette (see `--color-label-*` in style.css). */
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

// Classes are written in full: Tailwind does not detect built names.
/** Soft background and readable text (AA contrast checked by designTokens.test.ts). */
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

/** Solid fill, for pills and dots (never the only carrier of information). */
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

/** Text and icon in the tone, on a neutral background. */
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

/** Color names already saved by the statuses (see `STATUS_COLORS`). */
const LEGACY_NAMES: Record<string, Tone> = {
  gray: 'slate',
  yellow: 'amber',
  purple: 'brand',
}

/**
 * Tone of a saved color: name of a tone or former palette name; `undefined` otherwise (hexadecimal
 * or empty value).
 */
export function toneOf(value?: string): Tone | undefined {
  if (!value) return undefined
  const name = value.toLowerCase()
  if ((TONES as string[]).includes(name)) return name as Tone
  return LEGACY_NAMES[name]
}
