import { createI18n, type PluralizationRule } from 'vue-i18n'
import en from '@/locales/en.json'
import { LANGUAGES, type Language } from './languages'

export type MessageKey = keyof typeof en
export type MessageParams = Record<string, string | number | null | undefined>

const FALLBACK = 'en'
const STORAGE_KEY = 'language'
const PLURAL_ORDER: Intl.LDMLPluralRule[] = ['zero', 'one', 'two', 'few', 'many', 'other']

/**
 * The forms of a plural message follow the plural categories of its language, in CLDR order:
 * `one | other` in English, `one | few | many | other` in Polish. With fewer forms, the last one wins.
 */
function pluralRule(language: string): PluralizationRule {
  const rules = new Intl.PluralRules(language)
  const { pluralCategories } = rules.resolvedOptions()
  const categories = PLURAL_ORDER.filter((category) => pluralCategories.includes(category))
  return (count, forms) => Math.min(categories.indexOf(rules.select(count)), forms - 1)
}

const pluralRules: Record<string, PluralizationRule> = { [FALLBACK]: pluralRule(FALLBACK) }

export const i18n = createI18n<false>({
  legacy: false,
  locale: FALLBACK,
  fallbackLocale: FALLBACK,
  messages: { [FALLBACK]: en } as Record<string, Record<string, string>>,
  // Keys are flat: `list.empty.title` is one key, not a path in nested objects.
  messageResolver: (messages, key) => (messages as Record<string, string>)[key] ?? null,
  pluralRules,
  missingWarn: false,
  fallbackWarn: false,
  warnHtmlMessage: false,
})

/** Code of the active language. */
export const activeLanguage = (): string => i18n.global.locale.value

/**
 * Text of a message in the active language. A numeric `count` chooses the plural form and is
 * displayed with the number format of the language.
 */
export function t(key: MessageKey, params: MessageParams = {}): string {
  const named: Record<string, string | number> = {}
  for (const [name, value] of Object.entries(params)) named[name] = value ?? ''
  const { count } = params
  if (typeof count !== 'number') return i18n.global.t(key, named)
  named.count = new Intl.NumberFormat(formatLocale()).format(count)
  return i18n.global.t(key, named, { plural: count })
}

/**
 * Locale of dates, numbers and sorting: the regional variant asked by the browser when it speaks the
 * active language (`en-GB` rather than `en`), otherwise the language itself.
 */
export function formatLocale(): string {
  const language = activeLanguage()
  return navigator.languages?.find((tag) => baseOf(tag) === baseOf(language)) ?? language
}

const baseOf = (tag: string) => tag.toLowerCase().split('-')[0]

function storedLanguage(): string | null {
  try {
    return localStorage.getItem(STORAGE_KEY)
  } catch {
    return null
  }
}

/** The language chosen in the interface, then the first available one that the browser asks for. */
export function preferredLanguage(
  languages: readonly Language[] = LANGUAGES,
  wanted: readonly string[] = navigator.languages ?? [],
  stored = storedLanguage(),
): Language {
  const exact = (tag: string) =>
    languages.find((entry) => entry.code.toLowerCase() === tag.toLowerCase())
  const chosen = stored ? exact(stored) : undefined
  if (chosen) return chosen
  for (const tag of wanted) {
    const match = exact(tag) ?? languages.find((entry) => baseOf(entry.code) === baseOf(tag))
    if (match) return match
  }
  return languages.find((entry) => entry.code === FALLBACK) ?? { code: FALLBACK, name: 'English' }
}

/** Loads a language and makes it active. The interface stays in English when the file cannot be loaded. */
export async function activateLanguage(language: Language): Promise<void> {
  let code = FALLBACK
  if (language.load) {
    try {
      i18n.global.setLocaleMessage(language.code, (await language.load()).default)
      pluralRules[language.code] = pluralRule(language.code)
      code = language.code
    } catch (error) {
      console.error('Could not load the language.', error)
    }
  }
  i18n.global.locale.value = code
  document.documentElement.lang = code
}

/** Remembers the language of this browser. The page reloads: labels are read when a module loads. */
export function chooseLanguage(code: string): void {
  localStorage.setItem(STORAGE_KEY, code)
  window.location.reload()
}
