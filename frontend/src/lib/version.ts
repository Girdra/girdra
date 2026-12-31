/** SHA court du commit dont ce bundle est issu ; `dev` hors build d'image. */
export const FRONT_VERSION: string = import.meta.env.VITE_APP_VERSION?.trim() || 'dev'

/** Deux versions connues et différentes : le front et l'API ne viennent pas du même commit. */
export function versionsDiffer(front: string, api: string | null): boolean {
  return api !== null && front !== 'dev' && api !== 'dev' && front !== api
}
