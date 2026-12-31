import { activateLanguage, preferredLanguage } from './i18n'

// The language comes first: many modules read their labels as soon as they load.
void activateLanguage(preferredLanguage()).then(() => import('./bootstrap'))
