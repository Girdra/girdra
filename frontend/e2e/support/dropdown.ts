import type { Locator } from '@playwright/test'

export async function selectDropdown(trigger: Locator, value: string) {
  await trigger.press('ArrowDown')
  await trigger
    .page()
    .locator(`[data-option-value=${JSON.stringify(value)}]`)
    .press('Enter')
}
