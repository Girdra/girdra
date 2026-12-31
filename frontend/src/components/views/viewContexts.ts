import type { InjectionKey } from 'vue'
import type { InjectedViewContext } from './injectedView'

export const settingsViewKey: InjectionKey<InjectedViewContext> = Symbol('settings-view')
