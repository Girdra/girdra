/** Entry of the command palette and of the global search. */
export type PaletteItem = {
  label: string
  description?: string
  to?: string
  action?: () => void
}
