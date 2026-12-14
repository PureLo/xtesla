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
      meta: { titleKey: 'page.vehicle' },
    },
    {
      path: '/drives',
      name: 'drives',
      component: () => import('./views/DrivesView.vue'),
      meta: { titleKey: 'page.drives' },
    },
    {
      path: '/drives/:id',
      name: 'drive-detail',
      component: () => import('./views/DriveDetailView.vue'),
      meta: { titleKey: 'page.driveDetail' },
    },
    {
      path: '/charges',
      name: 'charges',
      component: () => import('./views/ChargesView.vue'),
      meta: { titleKey: 'page.charges' },
    },
    {
      path: '/charges/:id',
      name: 'charge-detail',
      component: () => import('./views/ChargeDetailView.vue'),
      meta: { titleKey: 'page.chargeDetail' },
    },
    {
      path: '/footprints',
      name: 'footprints',
      component: () => import('./views/FootprintsView.vue'),
      meta: { titleKey: 'page.footprints' },
    },
    {
      path: '/stats',
      name: 'stats',
      component: () => import('./views/StatsView.vue'),
      meta: { titleKey: 'page.stats' },
    },
    {
      path: '/sentry',
      name: 'sentry',
      component: () => import('./views/SentryView.vue'),
      meta: { titleKey: 'page.sentry' },
    },
  ],
  scrollBehavior(to, from, savedPosition) {
    if (savedPosition) {
      return new Promise((resolve) => {
        window.setTimeout(() => resolve(savedPosition), 320)
      })
    }
    if (to.path === from.path) {
      return false
    }
    return { top: 0 }
  },
})

export default router
