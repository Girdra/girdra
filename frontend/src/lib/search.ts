/** Texte sans accents ni majuscules : sert à comparer une saisie et des libellés. */
export function fold(text: string): string {
  return text.normalize('NFD').replace(/\p{M}/gu, '').toLocaleLowerCase('fr')
}

/** Vrai quand tous les mots de `query` apparaissent dans `text`, dans n'importe quel ordre. */
export function matches(text: string, query: string): boolean {
  const haystack = fold(text)
  return fold(query)
    .split(/\s+/)
    .filter(Boolean)
    .every((word) => haystack.includes(word))
}
