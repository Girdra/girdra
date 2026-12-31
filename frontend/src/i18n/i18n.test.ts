import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { h } from 'vue'
import { MessageText } from './MessageText'
import {
  formatAmount,
  formatDate,
  formatList,
  formatNumber,
  parseNumber,
  parseShortDate,
} from './format'
import { activateLanguage, activeLanguage, preferredLanguage, t } from './index'
import type { Language } from './languages'

const english: Language = { code: 'en', name: 'English' }
/** A fictional language: one file of messages and one line of declaration, like a real one. */
const pirate: Language = {
  code: 'en-x-pirate',
  name: 'Pirate',
  load: async () => ({
    default: {
      'common.cancel': 'Belay that',
      'board.count': '{count} doubloon | {count} doubloons',
    },
  }),
}
const languages = [english, pirate]

const browserLanguages = (...tags: string[]) =>
  vi.spyOn(navigator, 'languages', 'get').mockReturnValue(tags)

describe('interface language', () => {
  afterEach(() => activateLanguage(english))

  it('displays a declared language and announces it to the browser', async () => {
    await activateLanguage(pirate)

    expect(activeLanguage()).toBe('en-x-pirate')
    expect(document.documentElement.lang).toBe('en-x-pirate')
    expect(t('common.cancel')).toBe('Belay that')
    expect(t('board.count', { count: 2 })).toBe('2 doubloons')
  })

  it('displays a missing message in English', async () => {
    await activateLanguage(pirate)

    expect(t('common.close')).toBe('Close')
  })

  it('stays in English when the messages cannot be loaded', async () => {
    const log = vi.spyOn(console, 'error').mockImplementation(() => {})
    await activateLanguage({ ...pirate, load: () => Promise.reject(new Error('offline')) })

    expect(log).toHaveBeenCalled()
    expect(document.documentElement.lang).toBe('en')
    expect(t('common.cancel')).toBe('Cancel')
  })

  it('chooses the plural form with the rules of the language', async () => {
    const forms = ['one', 'few', 'many', 'other'].map((form) => `{count} ${form}`).join(' | ')
    await activateLanguage({
      code: 'pl',
      name: 'Polski',
      load: async () => ({ default: { 'board.count': forms } }),
    })

    expect([1, 2, 5, 22].map((count) => t('board.count', { count }))).toEqual([
      '1 one',
      '2 few',
      '5 many',
      '22 few',
    ])
  })

  it('follows the choice of the member, then the browser, then English', () => {
    expect(preferredLanguage(languages, ['de-DE', 'en-x-pirate', 'en'], null)).toBe(pirate)
    expect(preferredLanguage(languages, ['en-GB', 'en-x-pirate'], null)).toBe(english)
    expect(preferredLanguage(languages, ['en-GB'], 'en-x-pirate')).toBe(pirate)
    expect(preferredLanguage(languages, ['de-DE'], 'removed')).toBe(english)
  })

  it('places elements inside a translated sentence', () => {
    const wrapper = mount(() =>
      h('p', [
        h(
          MessageText,
          { message: 'githubRepositories.valuesHint' },
          { link: () => h('a', 'here') },
        ),
      ]),
    )

    expect(wrapper.text()).toBe('You can find these values in here.')
    expect(wrapper.get('a').text()).toBe('here')
  })
})

describe('formats', () => {
  it('writes and reads dates in the order of the region', () => {
    browserLanguages('en-US')
    expect(formatDate(new Date(2026, 2, 4))).toBe('Mar 4, 2026')
    expect(parseShortDate('3/4/2026')).toEqual(new Date(2026, 2, 4))

    browserLanguages('en-GB')
    expect(formatDate(new Date(2026, 2, 4))).toBe('4 Mar 2026')
    expect(parseShortDate('4/3/2026')).toEqual(new Date(2026, 2, 4))
    expect(parseShortDate('31/2/2026')).toBeUndefined()
  })

  it('writes and reads numbers', () => {
    browserLanguages('en-US')
    expect(formatNumber(1234.5)).toBe('1,234.5')
    expect(parseNumber('1,234.5')).toBe(1234.5)
    expect(parseNumber('12,5')).toBe(12.5)
    expect(parseNumber('abc')).toBeNaN()
  })

  it('keeps the exact digits of an amount', () => {
    browserLanguages('en-US')

    expect(formatAmount(1250)).toBe('€12.50')
    expect(formatAmount(-9007199254740993123n)).toBe('-€90,071,992,547,409,931.23')
  })

  it('joins the entries of a list', () => {
    expect(formatList(['a', 'b', 'c'])).toBe('a, b, and c')
  })
})
