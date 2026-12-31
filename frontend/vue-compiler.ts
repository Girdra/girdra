import { createRequire } from 'node:module'
import { registerTS } from 'vue/compiler-sfc'

// TypeScript 7 n'expose plus d'API JavaScript : le compilateur SFC de Vue en a besoin pour
// résoudre les types importés des composants shadcn-vue (ex. PrimitiveProps de reka-ui).
// On lui fournit TypeScript 5 (alias `typescript5`, outillage uniquement) ; tsc reste en 7.
registerTS(() => createRequire(import.meta.url)('typescript5'))
