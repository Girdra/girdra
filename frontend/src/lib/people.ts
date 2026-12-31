export type Person = { name: string; src?: string }

/** Initiales d'un nom : première lettre de ses deux premiers mots. */
export function initials(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean)
  const letters = words.slice(0, 2).map((word) => [...word][0] ?? '')
  return letters.join('').toUpperCase() || '?'
}
