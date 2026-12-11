import { createApp } from 'vue'
import App from './App.vue'
import router from './router'
import './style.css'
import { initI18n } from './i18n'
import { initTheme } from './theme'
import { loadVehicles } from './vehicles'

initTheme()
initI18n()
void loadVehicles().catch(() => undefined)
createApp(App).use(router).mount('#app')
