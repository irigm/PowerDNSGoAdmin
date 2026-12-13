<script setup>
import { ref } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useI18n, setLocale } from '../i18n/index.js'
import { useAuthStore } from '../stores/auth.js'
import { useToastStore } from '../stores/toast.js'
import { useBuildInfo, formatBuildDate } from '../composables/useBuildInfo.js'
const { t, locale } = useI18n()

const router = useRouter()
const route = useRoute()
const auth = useAuthStore()
const toast = useToastStore()
const { buildInfo } = useBuildInfo()

const step = ref('credentials')
const username = ref('')
const password = ref('')
const totpCode = ref('')
const useRecovery = ref(false)
const error = ref('')

async function handleLogin() {
  error.value = ''
  try {
    const data = await auth.login(username.value, password.value)
    if (data && data.totp_required) {
      step.value = 'totp'
      return
    }
    if (data.must_change_password) {
      router.push('/profile')
    } else {
      const redirect = route.query.redirect || '/'
      router.push(redirect)
    }
  } catch (e) {
    error.value = e.response?.data?.error || t('login.authError')
  }
}

async function handleTotp() {
  error.value = ''
  try {
    const payload = useRecovery.value
      ? { recovery_code: totpCode.value }
      : { code: totpCode.value }
    const data = await auth.loginTotp(payload)
    if (data.must_change_password) {
      router.push('/profile')
    } else {
      const redirect = route.query.redirect || '/'
      router.push(redirect)
    }
  } catch (e) {
    error.value = e.response?.data?.error || t('login.invalidCode')
  }
}

function goBack() {
  step.value = 'credentials'
  totpCode.value = ''
  useRecovery.value = false
  error.value = ''
}
</script>

<template>
  <div class="flex min-h-screen items-center justify-center bg-gray-50 px-4 dark:bg-gray-900">
    <div class="w-full max-w-md rounded-lg bg-white p-8 shadow-md dark:bg-gray-800">
      <div class="mb-4 flex justify-end">
        <div class="flex items-center gap-1 rounded-lg border border-gray-200 dark:border-gray-600">
          <button
            type="button"
            class="rounded-l-lg px-2 py-1 text-xs font-medium transition-colors"
            :class="locale === 'ru' ? 'bg-blue-600 text-white' : 'text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700'"
            :title="t('misc.russian')"
            @click="setLocale('ru')"
          >RU</button>
          <button
            type="button"
            class="rounded-r-lg px-2 py-1 text-xs font-medium transition-colors"
            :class="locale === 'en' ? 'bg-blue-600 text-white' : 'text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700'"
            title="English"
            @click="setLocale('en')"
          >EN</button>
        </div>
      </div>
      <div class="mb-6 text-center">
        <svg class="mx-auto h-12 w-12 text-blue-600" fill="none" viewBox="0 0 24 24" stroke="currentColor">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M20 7l-8-4-8 4m16 0l-8 4m8-4v10l-8 4m0-10L4 7m8 4v10M4 7v10l8 4" />
        </svg>
        <h1 class="mt-3 text-2xl font-bold">PowerDNS Admin</h1>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
          {{ step === 'totp' ? t('login.twoFactor') : t('login.signIn') }}
        </p>
      </div>

      <form v-if="step === 'credentials'" @submit.prevent="handleLogin" class="space-y-4">
        <div v-if="error" class="rounded-lg bg-red-50 p-3 text-sm text-red-700 dark:bg-red-900/30 dark:text-red-400">
          {{ error }}
        </div>

        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('login.username') }}</label>
          <input
            v-model="username"
            type="text"
            required
            autocomplete="username"
            class="w-full rounded-lg border border-gray-300 px-3 py-2 text-sm focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500 dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
        </div>

        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('login.password') }}</label>
          <input
            v-model="password"
            type="password"
            required
            autocomplete="current-password"
            class="w-full rounded-lg border border-gray-300 px-3 py-2 text-sm focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500 dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
        </div>

        <button
          type="submit"
          :disabled="auth.loading"
          class="w-full rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700 disabled:opacity-50"
        >
          {{ auth.loading ? t('login.loggingIn') : t('login.login') }}
        </button>
      </form>

      <form v-else @submit.prevent="handleTotp" class="space-y-4">
        <div v-if="error" class="rounded-lg bg-red-50 p-3 text-sm text-red-700 dark:bg-red-900/30 dark:text-red-400">
          {{ error }}
        </div>

        <div v-if="!useRecovery">
          <label class="mb-1 block text-sm font-medium">{{ t('login.totpCode') }}</label>
          <input
            v-model="totpCode"
            type="text"
            inputmode="numeric"
            autocomplete="one-time-code"
            maxlength="6"
            required
            placeholder="000000"
            class="w-full rounded-lg border border-gray-300 px-3 py-2 text-center text-lg tracking-widest focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500 dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
        </div>

        <div v-else>
          <label class="mb-1 block text-sm font-medium">{{ t('login.recoveryCode') }}</label>
          <input
            v-model="totpCode"
            type="text"
            required
            placeholder="XXXX-XXXX-XXXX"
            class="w-full rounded-lg border border-gray-300 px-3 py-2 text-sm focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500 dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
        </div>

        <div class="flex items-center justify-between text-sm">
          <button
            type="button"
            class="text-blue-600 hover:underline dark:text-blue-400"
            @click="useRecovery = !useRecovery"
          >
            {{ useRecovery ? t('login.useTotpCode') : t('login.useRecoveryCode') }}
          </button>
        </div>

        <button
          type="submit"
          :disabled="auth.loading || totpCode.length < 6"
          class="w-full rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700 disabled:opacity-50"
        >
          {{ auth.loading ? t('login.verifying') : t('login.verify') }}
        </button>

        <button
          type="button"
          class="w-full rounded-lg border border-gray-300 px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:border-gray-600 dark:text-gray-300 dark:hover:bg-gray-700"
          @click="goBack"
        >
          {{ t('login.backToLogin') }}
        </button>
      </form>

      <div
        v-if="buildInfo.loaded && (buildInfo.version || buildInfo.buildDate)"
        class="mt-6 space-y-1 border-t border-gray-200 pt-4 text-center text-xs text-gray-500 dark:border-gray-700 dark:text-gray-400"
      >
        <div v-if="buildInfo.version">{{ t('misc.version') }}: {{ buildInfo.version }}</div>
        <div v-if="formatBuildDate(buildInfo.buildDate)">{{ t('misc.buildDate') }}: {{ formatBuildDate(buildInfo.buildDate) }}</div>
      </div>
    </div>
  </div>
</template>
