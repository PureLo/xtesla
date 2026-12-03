import { createApp } from 'vue'
import App from './App.vue'
import { markUnauthenticated } from './auth'
import router from './router'
import './style.css'

window.addEventListener('xtesla:unauthorized', () => {
  markUnauthenticated()
  if (router.currentRoute.value.name !== 'login') {
    void router.replace({
      name: 'login',
      query: { redirect: router.currentRoute.value.fullPath },
    })
  }
})

createApp(App).use(router).mount('#app')
