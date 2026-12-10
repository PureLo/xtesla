import { createRouter, createWebHistory } from 'vue-router'
import ChargesView from './views/ChargesView.vue'
import DrivesView from './views/DrivesView.vue'
import OverviewView from './views/OverviewView.vue'
import StatsView from './views/StatsView.vue'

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
      meta: { title: '车辆' },
    },
    {
      path: '/drives',
      name: 'drives',
      component: DrivesView,
      meta: { title: '行程' },
    },
    {
      path: '/drives/:id',
      name: 'drive-detail',
      component: () => import('./views/DriveDetailView.vue'),
      meta: { title: '行程详情' },
    },
    {
      path: '/charges',
      name: 'charges',
      component: ChargesView,
      meta: { title: '充电' },
    },
    {
      path: '/charges/:id',
      name: 'charge-detail',
      component: () => import('./views/ChargeDetailView.vue'),
      meta: { title: '充电详情' },
    },
    {
      path: '/footprints',
      name: 'footprints',
      component: () => import('./views/FootprintsView.vue'),
      meta: { title: '足迹' },
    },
    {
      path: '/stats',
      name: 'stats',
      component: StatsView,
      meta: { title: '统计' },
    },
    {
      path: '/sentry',
      name: 'sentry',
      component: () => import('./views/SentryView.vue'),
      meta: { title: '哨兵' },
    },
  ],
  scrollBehavior: () => ({ top: 0 }),
})

export default router
