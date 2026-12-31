/// <reference types="vite/client" />
interface ImportMetaEnv {
  /** Version and commit of the image (--build-arg APP_VERSION). */
  readonly VITE_APP_VERSION?: string
  readonly VITE_SYNC_REPLICA_ENABLED?: string
}
declare module '*.vue' {
  import type { DefineComponent } from 'vue'
  const component: DefineComponent<Record<string, unknown>, Record<string, unknown>, unknown>
  export default component
}
