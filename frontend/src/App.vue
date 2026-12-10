<script setup lang="ts">
import { computed, watchEffect } from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'
import { useTopbarRefresh } from './refresh'

const route = useRoute()
const { refreshBusy, refreshPage } = useTopbarRefresh()
const pageTitle = computed(() => (route.meta.title as string | undefined) ?? '')

const isDrives = computed(() => route.path.startsWith('/drives'))
const isCharges = computed(() => route.path.startsWith('/charges'))
const isStats = computed(
  () => route.path === '/stats' || route.path === '/footprints',
)
const comfortableControls = computed(
  () => isCharges.value || route.path === '/sentry',
)

watchEffect(() => {
  document.title = pageTitle.value ? `${pageTitle.value} · xtesla` : 'xtesla'
})
</script>

<template>
  <div class="app-shell" :class="{ 'comfortable-controls': comfortableControls }">
    <header class="topbar">
      <div class="brand">
        <img class="brand-mark" src="/favicon.svg" alt="" aria-hidden="true" />
        <span class="brand-name">xtesla</span>
        <span v-if="pageTitle" class="brand-sep" aria-hidden="true"></span>
        <h1 v-if="pageTitle" class="topbar-title">{{ pageTitle }}</h1>
      </div>
      <div class="topbar-actions">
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
      </div>
    </header>

    <RouterView v-slot="{ Component, route: viewRoute }">
      <Transition name="page-swap" mode="out-in">
        <main
          :key="viewRoute.fullPath"
          class="page"
          :class="{
            'stats-page': viewRoute.path === '/stats',
            'footprints-page': viewRoute.path === '/footprints',
            'sentry-page': viewRoute.path === '/sentry',
          }"
        >
          <component :is="Component" />
        </main>
      </Transition>
    </RouterView>

    <nav class="tabbar" aria-label="主导航">
      <RouterLink
        to="/"
        class="tab"
        :class="{
          active:
            !isDrives &&
            !isCharges &&
            !isStats,
        }"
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
        to="/charges"
        class="tab charges-tab"
        :class="{ active: isCharges }"
      >
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M13 2 5 14h5l-1 8 8-12h-5l1-8Z" />
        </svg>
        <span>充电</span>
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
