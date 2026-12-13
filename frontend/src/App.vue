<script setup lang="ts">
import {
  computed,
  nextTick,
  onMounted,
  onUnmounted,
  ref,
  watch,
  watchEffect,
} from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'
import { locale, setLocale, t } from './i18n'
import type { Locale, MessageKey } from './i18n'
import { useTopbarRefresh } from './refresh'
import { setTheme, themePreference } from './theme'
import type { ThemePreference } from './theme'

const route = useRoute()
const { refreshBusy, refreshPage } = useTopbarRefresh()
const pageTitle = computed(() =>
  t((route.meta.titleKey as MessageKey | undefined) ?? 'page.vehicle'),
)
const settingsOpen = ref(false)
const settingsClose = ref<HTMLButtonElement | null>(null)
let previousOverflow = ''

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

function openSettings() {
  settingsOpen.value = true
}

function closeSettings() {
  settingsOpen.value = false
}

function chooseTheme(value: ThemePreference) {
  setTheme(value)
}

function chooseLocale(value: Locale) {
  setLocale(value)
}

function onSettingsKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && settingsOpen.value) {
    closeSettings()
  }
}

watch(settingsOpen, async (open) => {
  if (open) {
    previousOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    await nextTick()
    settingsClose.value?.focus()
    return
  }
  document.body.style.overflow = previousOverflow
})

onMounted(() => {
  document.addEventListener('keydown', onSettingsKeydown)
})

onUnmounted(() => {
  document.removeEventListener('keydown', onSettingsKeydown)
  document.body.style.overflow = previousOverflow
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
          class="topbar-settings"
          type="button"
          :aria-label="t('topbar.settings')"
          :title="t('topbar.settings')"
          :aria-expanded="settingsOpen"
          @click="openSettings"
        >
          <svg viewBox="0 0 24 24" aria-hidden="true">
            <circle cx="12" cy="12" r="3" />
            <path
              d="M19.4 15a1.7 1.7 0 0 0 .34 1.88l.06.06-2.83 2.83-.06-.06A1.7 1.7 0 0 0 15 19.4a1.7 1.7 0 0 0-1 .6 1.7 1.7 0 0 0-.4 1.1V21h-4v-.1A1.7 1.7 0 0 0 8.6 19.4a1.7 1.7 0 0 0-1.88.34l-.06.06-2.83-2.83.06-.06A1.7 1.7 0 0 0 4.6 15a1.7 1.7 0 0 0-.6-1 1.7 1.7 0 0 0-1.1-.4H3v-4h.1A1.7 1.7 0 0 0 4.6 8.6a1.7 1.7 0 0 0-.34-1.88l-.06-.06 2.83-2.83.06.06A1.7 1.7 0 0 0 9 4.6a1.7 1.7 0 0 0 1-.6 1.7 1.7 0 0 0 .4-1.1V3h4v.1A1.7 1.7 0 0 0 15.4 4.6a1.7 1.7 0 0 0 1.88-.34l.06-.06 2.83 2.83-.06.06A1.7 1.7 0 0 0 19.4 9c.1.4.35.75.7 1 .3.24.7.38 1.1.4h.1v4h-.1a1.7 1.7 0 0 0-1.8.6Z"
            />
          </svg>
        </button>
        <button
          class="topbar-refresh"
          :class="{ spinning: refreshBusy }"
          type="button"
          :disabled="refreshBusy"
          :aria-label="t('topbar.refresh')"
          :title="t('topbar.refresh')"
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
          :key="viewRoute.path"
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

    <nav class="tabbar" :aria-label="t('app.navigation')">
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
        <span>{{ t('nav.vehicle') }}</span>
      </RouterLink>
      <RouterLink to="/drives" class="tab" :class="{ active: isDrives }">
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M5 17h14M6 17l1.2-5.2A2 2 0 0 1 9.1 10h5.8a2 2 0 0 1 1.9 1.8L18 17" />
          <path d="M7 17v2m10-2v2M4 9h16" />
        </svg>
        <span>{{ t('nav.drives') }}</span>
      </RouterLink>
      <RouterLink
        to="/charges"
        class="tab charges-tab"
        :class="{ active: isCharges }"
      >
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M13 2 5 14h5l-1 8 8-12h-5l1-8Z" />
        </svg>
        <span>{{ t('nav.charges') }}</span>
      </RouterLink>
      <RouterLink
        to="/stats"
        class="tab stats-tab"
        :class="{ active: isStats }"
      >
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M5 20V10m7 10V4m7 16v-7" />
        </svg>
        <span>{{ t('nav.stats') }}</span>
      </RouterLink>
    </nav>

    <Teleport to="body">
      <Transition name="settings">
        <div
          v-if="settingsOpen"
          class="settings-layer"
          @click.self="closeSettings"
        >
          <section
            class="settings-sheet"
            role="dialog"
            aria-modal="true"
            :aria-labelledby="'settings-title'"
          >
            <header class="settings-head">
              <div>
                <p class="eyebrow">{{ t('settings.subtitle') }}</p>
                <h2 id="settings-title">{{ t('settings.title') }}</h2>
              </div>
              <button
                ref="settingsClose"
                class="settings-close"
                type="button"
                :aria-label="t('settings.close')"
                @click="closeSettings"
              >
                ×
              </button>
            </header>

            <div class="settings-group">
              <div class="settings-group-head">
                <span>{{ t('settings.appearance') }}</span>
                <strong>{{ t('settings.theme') }}</strong>
              </div>
              <div
                class="settings-options theme-options"
                role="group"
                :aria-label="t('settings.theme')"
              >
                <button
                  type="button"
                  :class="{ active: themePreference === 'system' }"
                  :aria-pressed="themePreference === 'system'"
                  @click="chooseTheme('system')"
                >
                  <svg viewBox="0 0 24 24" aria-hidden="true">
                    <rect x="3" y="4" width="18" height="13" rx="2" />
                    <path d="M8 21h8m-4-4v4M8 9h8" />
                  </svg>
                  {{ t('settings.themeSystem') }}
                </button>
                <button
                  type="button"
                  :class="{ active: themePreference === 'light' }"
                  :aria-pressed="themePreference === 'light'"
                  @click="chooseTheme('light')"
                >
                  <svg viewBox="0 0 24 24" aria-hidden="true">
                    <circle cx="12" cy="12" r="4" />
                    <path
                      d="M12 2v2m0 16v2M4.93 4.93l1.42 1.42m11.3 11.3 1.42 1.42M2 12h2m16 0h2M4.93 19.07l1.42-1.42m11.3-11.3 1.42-1.42"
                    />
                  </svg>
                  {{ t('settings.themeLight') }}
                </button>
                <button
                  type="button"
                  :class="{ active: themePreference === 'dark' }"
                  :aria-pressed="themePreference === 'dark'"
                  @click="chooseTheme('dark')"
                >
                  <svg viewBox="0 0 24 24" aria-hidden="true">
                    <path d="M20 15.2A8.5 8.5 0 0 1 8.8 4 8.5 8.5 0 1 0 20 15.2Z" />
                  </svg>
                  {{ t('settings.themeDark') }}
                </button>
              </div>
            </div>

            <div class="settings-group">
              <div class="settings-group-head">
                <span>{{ t('settings.language') }}</span>
                <strong>{{ locale === 'zh' ? 'zh-CN' : 'en-GB' }}</strong>
              </div>
              <div class="settings-options" role="group" :aria-label="t('settings.language')">
                <button
                  type="button"
                  :class="{ active: locale === 'zh' }"
                  :aria-pressed="locale === 'zh'"
                  @click="chooseLocale('zh')"
                >
                  <span class="settings-lang-mark">中</span>
                  {{ t('settings.languageZh') }}
                </button>
                <button
                  type="button"
                  :class="{ active: locale === 'en' }"
                  :aria-pressed="locale === 'en'"
                  @click="chooseLocale('en')"
                >
                  <span class="settings-lang-mark">EN</span>
                  {{ t('settings.languageEn') }}
                </button>
              </div>
            </div>

            <p class="settings-note">{{ t('settings.persist') }}</p>
          </section>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>
