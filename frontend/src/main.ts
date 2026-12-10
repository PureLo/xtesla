import { createApp } from 'vue'
import App from './App.vue'
import router from './router'
import './style.css'
import { loadVehicles } from './vehicles'

void loadVehicles().catch(() => undefined)
createApp(App).use(router).mount('#app')
