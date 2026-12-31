import { createRequire } from 'node:module'
import { registerTS } from 'vue/compiler-sfc'

// TypeScript 7 no longer exposes a JavaScript API: the SFC compiler of Vue needs one to resolve the
// types imported by the shadcn-vue components (for example PrimitiveProps from reka-ui). It is
// given TypeScript 5 (`typescript5` alias, tooling only); tsc stays on version 7.
registerTS(() => createRequire(import.meta.url)('typescript5'))
