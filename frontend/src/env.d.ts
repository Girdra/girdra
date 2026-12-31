/// <reference types="vite/client" />
interface ImportMetaEnv {
  /** SHA court du commit du build (injecté par l'image : --build-arg GIT_SHA). */
  readonly VITE_APP_VERSION?: string
  readonly VITE_SYNC_REPLICA_ENABLED?: string
}
declare module '*.vue' {
  import type { DefineComponent } from 'vue'
  const component: DefineComponent<Record<string, unknown>, Record<string, unknown>, unknown>
  export default component
}
