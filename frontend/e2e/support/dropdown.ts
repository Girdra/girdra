import { expect, type Locator } from '@playwright/test'

export async function selectDropdown(trigger: Locator, value: string) {
  const page = trigger.page()

  await trigger.press('ArrowDown')
  // The list mounts its options again when it opens, then takes the focus: an
  // option found before that may leave the page.
  await expect(page.locator('[role="listbox"]:focus, [role="listbox"] :focus')).toHaveCount(1)
  await page.locator(`[data-option-value=${JSON.stringify(value)}]`).press('Enter')
}
