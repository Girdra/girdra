import { expect, test, type Page } from '@playwright/test'
import { mockGitHub } from './support/github'
import { baseItem, mockApp, type Item } from './support/lists'

const items: Item[] = [
  {
    ...baseItem,
    id: 'p',
    title: 'Renovate the kitchen',
    status: 'To do',
    order: 1024,
    version: 1,
    isParent: true,
  },
  {
    ...baseItem,
    id: 'c',
    title: 'Choose the furniture',
    status: 'In progress',
    order: 2048,
    version: 1,
    parentId: 'p',
    depth: 1,
  },
]

/** Visible controls smaller than `min` px, except running text and hidden controls. */
async function smallTargets(page: Page) {
  return page.evaluate(() => {
    const out: string[] = []
    const selector =
      'button, a[href], input:not([type=hidden]), select, textarea, [role=tab], [role=menuitem], [role=menuitemcheckbox]'
    for (const el of document.querySelectorAll<HTMLElement>(selector)) {
      const rect = el.getBoundingClientRect()
      if (rect.width === 0 || rect.height === 0 || getComputedStyle(el).visibility === 'hidden')
        continue
      if (el.closest('.sr-only, [aria-hidden="true"]')) continue
      // a link inside a sentence does not need to be enlarged (WCAG 2.5.8)
      if (el.tagName === 'A' && el.parentElement?.matches('p, li, span, dd')) continue
      // a native checkbox or radio button only resizes up to 28 px: at least 24 px
      const native = el instanceof HTMLInputElement && ['checkbox', 'radio'].includes(el.type)
      const min = native ? 24 : 44
      if (rect.width < min - 0.5 || rect.height < min - 0.5) {
        const name =
          el.getAttribute('aria-label') || el.textContent || el.getAttribute('placeholder') || ''
        out.push(
          `${el.tagName.toLowerCase()} ${Math.round(rect.width)}×${Math.round(rect.height)} “${name.trim().slice(0, 40)}”`,
        )
      }
    }
    return out
  })
}

const SCREENS: Array<{ name: string; path: string; open?: (page: Page) => Promise<void> }> = [
  { name: 'list', path: '/lists?listId=list-1' },
  { name: 'board', path: '/lists?listId=list-1&view=builtin:board:list-1' },
  { name: 'tableau', path: '/lists?listId=list-1&view=builtin:table:list-1' },
  { name: 'item types', path: '/settings/types' },
  { name: 'templates', path: '/settings/templates' },
  { name: 'Inbox', path: '/notifications' },
  {
    name: 'automations of a GitHub repository',
    path: '/apps/github/connector',
    open: async (page) => {
      await page.getByRole('button', { name: 'Edit acme/mobile' }).click()
      await page.getByRole('dialog', { name: 'acme/mobile' }).waitFor()
    },
  },
  {
    name: 'item panel',
    path: '/lists?listId=list-1',
    open: async (page) => {
      await page.locator('[data-dnd-id="p"]').click({ position: { x: 4, y: 4 } })
      await page.getByRole('dialog', { name: 'Item details' }).waitFor()
    },
  },
  {
    name: 'item creation',
    path: '/lists?listId=list-1',
    open: async (page) => {
      await page
        .getByRole('button', { name: /New item/ })
        .first()
        .click()
      await page.getByRole('dialog', { name: 'New item' }).waitFor()
    },
  },
]

test.describe('touch targets', { tag: '@mobile' }, () => {
  for (const screen of SCREENS) {
    test(`at least 44 px: ${screen.name}`, async ({ page }) => {
      await mockApp(
        page,
        items.map((entry) => ({ ...entry })),
      )
      if (screen.path.startsWith('/apps/github')) await mockGitHub(page)
      await page.goto(screen.path)
      await page.waitForLoadState('networkidle')
      await screen.open?.(page)
      await page.waitForTimeout(400)
      expect(await smallTargets(page)).toEqual([])
    })
  }
})
