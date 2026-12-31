/** Version and commit of this bundle, such as `1.2.3+1a2b3c4d5e6f`; `dev` outside a published image. */
export const FRONT_VERSION: string = import.meta.env.VITE_APP_VERSION?.trim() || 'dev'

/** Two known and different versions: the front end and the API do not come from the same commit. */
export function versionsDiffer(front: string, api: string | null): boolean {
  return api !== null && front !== 'dev' && api !== 'dev' && front !== api
}

/** Source code of the running version, offered to every user as section 13 of the AGPL requires. */
export function sourceUrl(version: string): string {
  const commit = version.split('+')[1]
  return `https://github.com/NyeKo-ItL/girdra${commit ? `/tree/${commit}` : ''}`
}
