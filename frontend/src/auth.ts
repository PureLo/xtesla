import { reactive } from 'vue'
import { api } from './api'

export const authState = reactive({
  authenticated: false,
  checked: false,
  checking: false,
})

let pendingCheck: Promise<boolean> | null = null

export function checkSession(force = false): Promise<boolean> {
  if (!force && authState.checked) {
    return Promise.resolve(authState.authenticated)
  }
  if (pendingCheck) {
    return pendingCheck
  }

  authState.checking = true
  pendingCheck = api
    .authSession()
    .then((result) => {
      authState.authenticated = result.authenticated
      return result.authenticated
    })
    .catch(() => {
      authState.authenticated = false
      return false
    })
    .finally(() => {
      authState.checked = true
      authState.checking = false
      pendingCheck = null
    })
  return pendingCheck
}

export async function logout(): Promise<void> {
  try {
    await api.authLogout()
  } finally {
    authState.authenticated = false
    authState.checked = true
  }
}

export function markUnauthenticated(): void {
  authState.authenticated = false
  authState.checked = true
}
