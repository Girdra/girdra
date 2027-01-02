import { ref, watch } from 'vue'

export const SETTINGS_TABS = ['general', 'security', 'notifications', 'portal', 'system'] as const
export type SettingsTab = (typeof SETTINGS_TABS)[number]

const STORAGE_KEY = 'girdra-settings-tab'

function stored(): SettingsTab {
  try {
    const value = localStorage.getItem(STORAGE_KEY)
    return SETTINGS_TABS.find((tab) => tab === value) ?? 'general'
  } catch {
    return 'general'
  }
}

/** Tab of the settings page: the last one opened is remembered in this browser. */
export function useSettingsTab() {
  const tab = ref<SettingsTab>(stored())
  watch(tab, (value) => {
    try {
      localStorage.setItem(STORAGE_KEY, value)
    } catch {
      // Storage refused: the tab is just not remembered.
    }
  })
  return tab
}
