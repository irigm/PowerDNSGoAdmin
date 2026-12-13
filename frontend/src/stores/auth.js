import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { authApi, totpApi } from '../api/index.js'

export const useAuthStore = defineStore('auth', () => {
  const user = ref(null)
  const loading = ref(false)
  const initialized = ref(false)

  const isAuthenticated = computed(() => user.value !== null)
  const isAdmin = computed(() => user.value?.role === 'admin')

  async function login(username, password) {
    loading.value = true
    try {
      const data = await authApi.login(username, password)
      if (data.totp_required) {
        return { totp_required: true }
      }
      user.value = data
      return data
    } finally {
      loading.value = false
    }
  }

  async function loginTotp(codeOrRecovery) {
    loading.value = true
    try {
      const data = await totpApi.loginTotp(codeOrRecovery)
      user.value = data
      return data
    } finally {
      loading.value = false
    }
  }

  async function logout() {
    try {
      await authApi.logout()
    } finally {
      user.value = null
    }
  }

  function forceLogout() {
    user.value = null
  }

  async function fetchMe() {
    if (initialized.value) return
    loading.value = true
    try {
      const data = await authApi.me()
      user.value = data
    } catch {
      user.value = null
    } finally {
      loading.value = false
      initialized.value = true
    }
  }

  async function changePassword(currentPassword, newPassword) {
    await authApi.changePassword(currentPassword, newPassword)
    if (user.value) {
      user.value = { ...user.value, must_change_password: false }
    }
  }

  return {
    user,
    loading,
    initialized,
    isAuthenticated,
    isAdmin,
    login,
    loginTotp,
    logout,
    forceLogout,
    fetchMe,
    changePassword
  }
})
