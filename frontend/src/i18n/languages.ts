/** Messages of a language: the keys of `en.json`. A missing one is displayed in English. */
export type Messages = Record<string, string>

export type Language = {
  /** BCP 47 code, written in the `lang` attribute of the page. */
  code: string
  /** Name of the language in that language, for the selector. */
  name: string
  /** Loads the messages. English is always part of the application: it is the fallback. */
  load?: () => Promise<{ default: Messages }>
}

/**
 * Languages of the interface. To add one: create `src/locales/<code>.json`, then add its line here, e.g.
 * `{ code: 'de', name: 'Deutsch', load: () => import('@/locales/de.json') },`
 */
export const LANGUAGES: readonly Language[] = [{ code: 'en', name: 'English' }]
