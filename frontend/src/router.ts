import { createRouter, createWebHistory } from 'vue-router'
import OverviewView from './views/OverviewView.vue'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/login',
      redirect: '/',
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

export default router
