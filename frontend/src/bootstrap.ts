import { createApp } from 'vue'
import App from './App.vue'
import router from './router'
import './style.css'
import { registerServiceWorker } from './pwa/registerServiceWorker'
import { initTheme } from './composables/useTheme'
import { ensureRandomUuid } from './lib/randomUuid'

ensureRandomUuid()
initTheme()
createApp(App).use(router).mount('#app')
void registerServiceWorker()
