<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'

const route = useRoute()

const redirectTarget = computed(() => {
  const value = route.query.redirect
  if (typeof value !== 'string') {
    return '/'
  }
  return value.startsWith('/') && !value.startsWith('//') ? value : '/'
})

const loginAction = computed(
  () => `/api/auth/login?redirect=${encodeURIComponent(redirectTarget.value)}`,
)

const errorMessage = computed(() => {
  switch (route.query.error) {
    case 'wrong':
      return '密码错误，请重新输入'
    case 'locked':
      return '尝试次数过多，请 10 分钟后再试'
    case 'bad':
      return '登录请求无效，请重试'
    default:
      return ''
  }
})
</script>

<template>
  <section class="view login-view">
    <div class="login-card card">
      <img class="login-mark" src="/favicon.svg" alt="" aria-hidden="true" />
      <p class="eyebrow">XTESLA</p>
      <h1>登录</h1>
      <p class="login-note">
        请输入访问密码；账号固定为 xtesla，仅用于浏览器记住密码。
      </p>

      <form
        class="login-form"
        method="post"
        :action="loginAction"
        autocomplete="on"
      >
        <label for="login-username">账号</label>
        <input
          id="login-username"
          type="text"
          name="username"
          value="xtesla"
          autocomplete="username"
          autocapitalize="off"
          spellcheck="false"
        />
        <label for="login-password">密码</label>
        <input
          id="login-password"
          name="password"
          type="password"
          autocomplete="current-password"
          autocapitalize="off"
          spellcheck="false"
          placeholder="输入访问密码"
          required
          autofocus
        />
        <p v-if="errorMessage" class="login-error" role="alert">
          {{ errorMessage }}
        </p>
        <button class="button login-submit" type="submit">登录</button>
      </form>
    </div>
  </section>
</template>
