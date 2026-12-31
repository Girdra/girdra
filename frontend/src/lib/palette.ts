/** Entrée de la palette de commandes et de la recherche globale. */
export type PaletteItem = {
  label: string
  description?: string
  to?: string
  action?: () => void
}
