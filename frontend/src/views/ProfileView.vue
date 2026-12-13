<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth.js'
import { useToastStore } from '../stores/toast.js'
import { authApi } from '../api/index.js'
import AppLayout from '../components/AppLayout.vue'
import TotpSetup from '../components/TotpSetup.vue'
import SessionList from '../components/SessionList.vue'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const router = useRouter()
const auth = useAuthStore()
const toast = useToastStore()

const currentPassword = ref('')
const newPassword = ref('')
const confirmPassword = ref('')
const loading = ref(false)
const errors = ref({})

const mustChange = ref(auth.user?.must_change_password === true)

const emailValue = ref(auth.user?.email || '')
const emailSaving = ref(false)

async function saveEmail() {
  emailSaving.value = true
  try {
    const updated = await authApi.updateProfile(emailValue.value.trim())
    auth.user = { ...auth.user, ...updated }
    toast.push({ type: 'success', text: t('profile.emailSaved') })
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('records.saveError') })
  } finally {
    emailSaving.value = false
  }
}

function validate() {
  errors.value = {}
  if (!currentPassword.value) {
    errors.value.current = t('profile.currentPasswordRequired')
  }
  if (!newPassword.value || newPassword.value.length < 8) {
    errors.value.newPw = t('users.passwordMin')
  }
  if (newPassword.value !== confirmPassword.value) {
    errors.value.confirm = t('profile.passwordsNoMatch')
  }
  return Object.keys(errors.value).length === 0
}

async function handleSubmit() {
  if (!validate()) return
  loading.value = true
  try {
    await auth.changePassword(currentPassword.value, newPassword.value)
    toast.push({ type: 'success', text: t('profile.passwordChanged') })
    currentPassword.value = ''
    newPassword.value = ''
    confirmPassword.value = ''
    mustChange.value = false
    if (auth.user?.must_change_password === false) {
      router.push('/')
    }
  } catch (e) {
    errors.value.current = e.response?.data?.error || t('profile.passwordChangeError')
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <AppLayout>
    <div class="mx-auto max-w-2xl space-y-6">
      <div v-if="mustChange" class="rounded-lg bg-yellow-50 p-4 text-sm text-yellow-800 dark:bg-yellow-900/30 dark:text-yellow-300">
        {{ t('profile.mustChangeDefault') }}
      </div>

      <div>
        <h1 class="text-2xl font-bold">{{ t('profile.title') }}</h1>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
          {{ auth.user?.username }} &middot;
          {{ auth.user?.role === 'admin' ? t('common.admin') : t('common.user') }}
        </p>
      </div>

      <form @submit.prevent="handleSubmit" class="space-y-4 rounded-lg border border-gray-200 bg-white p-6 dark:border-gray-700 dark:bg-gray-800">
        <h2 class="text-lg font-semibold">{{ t('profile.changePassword') }}</h2>

        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('profile.currentPassword') }}</label>
          <input
            v-model="currentPassword"
            type="password"
            autocomplete="current-password"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm focus:border-blue-500 focus:outline-none dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
          <p v-if="errors.current" class="mt-1 text-sm text-red-600">{{ errors.current }}</p>
        </div>

        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('profile.newPassword') }}</label>
          <input
            v-model="newPassword"
            type="password"
            autocomplete="new-password"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm focus:border-blue-500 focus:outline-none dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
          <p v-if="errors.newPw" class="mt-1 text-sm text-red-600">{{ errors.newPw }}</p>
        </div>

        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('profile.confirmPassword') }}</label>
          <input
            v-model="confirmPassword"
            type="password"
            autocomplete="new-password"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm focus:border-blue-500 focus:outline-none dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
          <p v-if="errors.confirm" class="mt-1 text-sm text-red-600">{{ errors.confirm }}</p>
        </div>

        <button
          type="submit"
          :disabled="loading"
          class="w-full rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700 disabled:opacity-50"
        >
          {{ loading ? t('common.saving') : t('profile.changePasswordBtn') }}
        </button>
      </form>

      <div class="rounded-lg border border-gray-200 bg-white p-6 dark:border-gray-700 dark:bg-gray-800">
        <h2 class="mb-4 text-lg font-semibold">{{ t('login.twoFactor') }}</h2>
        <div class="space-y-4 rounded-lg border border-gray-200 bg-white p-6 dark:border-gray-700 dark:bg-gray-800">
        <h2 class="text-lg font-semibold">{{ t('profile.emailNotifications') }}</h2>
        <p class="text-sm text-gray-500 dark:text-gray-400">
          {{ t('profile.emailDesc') }}
        </p>
        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('profile.emailAddress') }}</label>
          <input
            v-model="emailValue"
            type="email"
            placeholder="user@example.org"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
        </div>
        <div class="flex justify-end">
          <button
            type="button"
            :disabled="emailSaving"
            class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
            @click="saveEmail"
          >
            {{ emailSaving ? t('common.saving') : t('profile.saveEmail') }}
          </button>
        </div>
      </div>

      <TotpSetup />
      </div>

      <div class="rounded-lg border border-gray-200 bg-white p-6 dark:border-gray-700 dark:bg-gray-800">
        <h2 class="mb-4 text-lg font-semibold">{{ t('profile.activeSessions') }}</h2>
        <SessionList />
      </div>
    </div>
  </AppLayout>
</template>
