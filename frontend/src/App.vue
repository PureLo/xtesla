<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'
import { logout } from './auth'
import { useTopbarRefresh } from './refresh'

const route = useRoute()
const router = useRouter()
const { refreshBusy, refreshPage } = useTopbarRefresh()

const isLogin = computed(() => route.name === 'login')
const isDrives = computed(() => route.path.startsWith('/drives'))
const isStats = computed(() => route.path === '/stats')
const isFootprints = computed(() => route.path === '/footprints')

async function handleLogout() {
  await logout()
  await router.replace({ name: 'login' })
}
</script>

<template>
  <div class="app-shell">
    <header class="topbar">
      <div class="brand">
        <img class="brand-mark" src="/favicon.svg" alt="" aria-hidden="true" />
        <span>xtesla</span>
      </div>
      <div v-if="!isLogin" class="topbar-actions">
        <button
          class="topbar-refresh"
          :class="{ spinning: refreshBusy }"
          type="button"
          :disabled="refreshBusy"
          aria-label="清除缓存并刷新整页"
          title="清除缓存并刷新整页"
          @click="refreshPage"
        >
          <svg viewBox="0 0 24 24" aria-hidden="true">
            <path d="M20 11a8 8 0 1 0-2.35 6.65" />
            <path d="M20 4v7h-7" />
          </svg>
        </button>
        <button
          class="topbar-refresh"
          type="button"
          aria-label="退出登录"
          title="退出登录"
          @click="handleLogout"
        >
          <svg viewBox="0 0 24 24" aria-hidden="true">
            <path d="M14 4h4a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-4" />
            <path d="M10 8l-4 4 4 4M6 12h9" />
          </svg>
        </button>
      </div>
    </header>

    <main
      class="page"
      :class="{
        'stats-page': isStats,
        'footprints-page': isFootprints,
        'login-page': isLogin,
      }"
    >
      <RouterView />
    </main>

    <nav v-if="!isLogin" class="tabbar" aria-label="主导航">
      <RouterLink
        to="/"
        class="tab"
        :class="{ active: !isDrives && !isStats && !isFootprints }"
      >
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path
            d="M4 10.5 12 4l8 6.5V20a1 1 0 0 1-1 1h-5v-6H10v6H5a1 1 0 0 1-1-1v-9.5Z"
          />
        </svg>
        <span>车辆</span>
      </RouterLink>
      <RouterLink to="/drives" class="tab" :class="{ active: isDrives }">
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M5 17h14M6 17l1.2-5.2A2 2 0 0 1 9.1 10h5.8a2 2 0 0 1 1.9 1.8L18 17" />
          <path d="M7 17v2m10-2v2M4 9h16" />
        </svg>
        <span>行程</span>
      </RouterLink>
      <RouterLink
        to="/footprints"
        class="tab"
        :class="{ active: isFootprints }"
      >
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M12 21s7-5.2 7-11a7 7 0 1 0-14 0c0 5.8 7 11 7 11Z" />
          <circle cx="12" cy="10" r="2.2" />
        </svg>
        <span>足迹</span>
      </RouterLink>
      <RouterLink
        to="/stats"
        class="tab stats-tab"
        :class="{ active: isStats }"
      >
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M5 20V10m7 10V4m7 16v-7" />
        </svg>
        <span>统计</span>
      </RouterLink>
    </nav>
  </div>
</template>
