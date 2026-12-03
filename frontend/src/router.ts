import { createRouter, createWebHistory } from 'vue-router'
import { checkSession } from './auth'
import OverviewView from './views/OverviewView.vue'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/login',
      name: 'login',
      component: () => import('./views/LoginView.vue'),
      meta: { public: true },
    },
    {
      path: '/',
      name: 'overview',
      component: OverviewView,
    },
    {
      path: '/drives',
      name: 'drives',
      component: () => import('./views/DrivesView.vue'),
    },
    {
      path: '/drives/:id',
      name: 'drive-detail',
      component: () => import('./views/DriveDetailView.vue'),
    },
    {
      path: '/footprints',
      name: 'footprints',
      component: () => import('./views/FootprintsView.vue'),
    },
    {
      path: '/stats',
      name: 'stats',
      component: () => import('./views/StatsView.vue'),
    },
  ],
  scrollBehavior: () => ({ top: 0 }),
})

router.beforeEach(async (to) => {
  const authenticated = await checkSession()
  if (to.meta.public) {
    return to.name === 'login' && authenticated ? { name: 'overview' } : true
  }
  if (!authenticated) {
    return {
      name: 'login',
      query: { redirect: to.fullPath },
    }
  }
  return true
})

export default router
