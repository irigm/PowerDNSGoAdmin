<script setup>
import { ref, onMounted } from 'vue'
import { totpApi } from '../api/index.js'
import { useAuthStore } from '../stores/auth.js'
import { useToastStore } from '../stores/toast.js'
import Modal from './Modal.vue'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const toast = useToastStore()
const auth = useAuthStore()

const loading = ref(true)
const enabled = ref(false)
const confirmed = ref(false)
const recoveryCodesLeft = ref(0)
const mustChange = ref(false)

const setupSecret = ref('')
const setupOtpauthUrl = ref('')
const setupQrDataUrl = ref('')
const confirmCode = ref('')
const setupLoading = ref(false)
const setupError = ref('')
const revealedCodes = ref([])
const codesCopied = ref(false)

const showDisableDialog = ref(false)
const disablePassword = ref('')
const disableLoading = ref(false)

onMounted(async () => {
  mustChange.value = auth.user?.must_change_password === true
  try {
    const data = await totpApi.getStatus()
    enabled.value = data.enabled
    confirmed.value = data.confirmed
    recoveryCodesLeft.value = data.recovery_codes_left || 0
  } catch {
    enabled.value = false
  } finally {
    loading.value = false
  }
})

async function startSetup() {
  setupLoading.value = true
  setupError.value = ''
  try {
    const data = await totpApi.setup()
    setupSecret.value = data.secret
    setupOtpauthUrl.value = data.otpauth_url
    setupQrDataUrl.value = data.qr_data_url
  } catch (e) {
    setupError.value = e.response?.data?.error || t('totp.setupError')
  } finally {
    setupLoading.value = false
  }
}

async function confirmSetup() {
  if (confirmCode.value.length < 6) return
  setupLoading.value = true
  setupError.value = ''
  try {
    const data = await totpApi.confirm(confirmCode.value)
    revealedCodes.value = data.recovery_codes || []
    enabled.value = true
    confirmed.value = true
    toast.push({ type: 'success', text: t('totp.enabled') })
  } catch (e) {
    setupError.value = e.response?.data?.error || t('login.invalidCode')
  } finally {
    setupLoading.value = false
  }
}

function copySecret() {
  navigator.clipboard.writeText(setupSecret.value)
  toast.push({ type: 'success', text: t('totp.secretCopied') })
}

function copyAllCodes() {
  const text = revealedCodes.value.join('\n')
  navigator.clipboard.writeText(text)
  codesCopied.value = true
  toast.push({ type: 'success', text: t('totp.codesCopied') })
}

function downloadCodes() {
  const text = revealedCodes.value.join('\n')
  const blob = new Blob([text], { type: 'text/plain' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = 'recovery-codes.txt'
  document.body.appendChild(a)
  a.click()
  document.body.removeChild(a)
  URL.revokeObjectURL(url)
}

async function handleDisable() {
  if (!disablePassword.value) return
  disableLoading.value = true
  try {
    await totpApi.remove(disablePassword.value)
    enabled.value = false
    confirmed.value = false
    recoveryCodesLeft.value = 0
    showDisableDialog.value = false
    disablePassword.value = ''
    setupSecret.value = ''
    setupOtpauthUrl.value = ''
    setupQrDataUrl.value = ''
    confirmCode.value = ''
    revealedCodes.value = []
    toast.push({ type: 'success', text: t('totp.disabled') })
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('totp.disableError') })
  } finally {
    disableLoading.value = false
  }
}
</script>

<template>
  <div class="space-y-4">
    <div v-if="loading" class="text-sm text-gray-500 dark:text-gray-400">{{ t('common.loading') }}</div>

    <template v-else>
      <div v-if="mustChange" class="rounded-lg bg-yellow-50 p-3 text-sm text-yellow-700 dark:bg-yellow-900/30 dark:text-yellow-300">
        {{ t('totp.enableInstructions') }}
      </div>

      <template v-else>
        <div v-if="confirmed && revealedCodes.length === 0" class="space-y-3">
          <div class="flex items-center gap-2">
            <span class="inline-flex items-center rounded-full bg-green-100 px-2.5 py-0.5 text-xs font-medium text-green-800 dark:bg-green-900/30 dark:text-green-400">
              {{ t('totp.enabled') }}
            </span>
          </div>
          <p class="text-sm text-gray-600 dark:text-gray-400">
            {{ t('totp.recoveryLeft') }} <strong>{{ recoveryCodesLeft }}</strong>
          </p>
          <button
            class="rounded-lg border border-red-300 px-4 py-2 text-sm text-red-600 hover:bg-red-50 dark:border-red-700 dark:text-red-400 dark:hover:bg-red-900/30"
            @click="showDisableDialog = true"
          >
            {{ t('totp.disable2fa') }}
          </button>
        </div>

        <template v-else>
          <div v-if="revealedCodes.length > 0" class="space-y-3">
            <div class="rounded-lg border border-yellow-300 bg-yellow-50 p-4 dark:border-yellow-700 dark:bg-yellow-900/30">
              <p class="mb-2 text-sm font-medium text-yellow-800 dark:text-yellow-300">
                {{ t('totp.saveRecovery') }}
              </p>
              <div class="mb-3 rounded bg-white p-3 font-mono text-xs dark:bg-gray-700">
                <div v-for="(code, i) in revealedCodes" :key="i" class="py-0.5">{{ code }}</div>
              </div>
              <div class="flex gap-2">
                <button
                  class="rounded bg-gray-200 px-3 py-1.5 text-sm hover:bg-gray-300 dark:bg-gray-600 dark:hover:bg-gray-500"
                  @click="copyAllCodes"
                >
                  {{ codesCopied ? t('common.copied') : t('totp.copyAll') }}
                </button>
                <button
                  class="rounded bg-gray-200 px-3 py-1.5 text-sm hover:bg-gray-300 dark:bg-gray-600 dark:hover:bg-gray-500"
                  @click="downloadCodes"
                >
                  {{ t('totp.downloadTxt') }}
                </button>
              </div>
            </div>
            <button
              class="rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700"
              @click="revealedCodes = []"
            >
              {{ t('totp.done') }}
            </button>
          </div>

          <div v-else-if="setupQrDataUrl" class="space-y-4">
            <p class="text-sm text-gray-600 dark:text-gray-400">
              {{ t('totp.scanQr') }}
            </p>
            <div class="flex justify-center">
              <img :src="setupQrDataUrl" :alt="t('totp.qrAlt')" class="rounded-lg border dark:border-gray-600" />
            </div>
            <div>
              <p class="mb-1 text-xs text-gray-500 dark:text-gray-400">{{ t('totp.enterSecretManually') }}</p>
              <div class="flex gap-2">
                <code class="flex-1 overflow-x-auto rounded bg-gray-100 px-3 py-2 text-sm dark:bg-gray-700">{{ setupSecret }}</code>
                <button
                  class="shrink-0 rounded bg-gray-200 px-3 py-2 text-sm hover:bg-gray-300 dark:bg-gray-600 dark:hover:bg-gray-500"
                  @click="copySecret"
                >
                  {{ t('common.copy') }}
                </button>
              </div>
            </div>
            <div v-if="setupError" class="rounded-lg bg-red-50 p-3 text-sm text-red-700 dark:bg-red-900/30 dark:text-red-400">
              {{ setupError }}
            </div>
            <div>
              <label class="mb-1 block text-sm font-medium">{{ t('totp.appCode') }}</label>
              <input
                v-model="confirmCode"
                type="text"
                inputmode="numeric"
                autocomplete="one-time-code"
                maxlength="6"
                placeholder="000000"
                class="w-full rounded border border-gray-300 px-3 py-2 text-center text-lg tracking-widest dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
              />
            </div>
            <div class="flex justify-end gap-2">
              <button
                class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700"
                @click="setupQrDataUrl = ''; setupSecret = ''; confirmCode = ''"
              >
                {{ t('common.cancel') }}
              </button>
              <button
                :disabled="setupLoading || confirmCode.length < 6"
                class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
                @click="confirmSetup"
              >
                {{ setupLoading ? t('bulk.checking') : t('common.confirm') }}
              </button>
            </div>
          </div>

          <div v-else class="space-y-3">
            <p class="text-sm text-gray-600 dark:text-gray-400">
              {{ t('totp.enable2faHint') }}
            </p>
            <button
              :disabled="setupLoading"
              class="rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700 disabled:opacity-50"
              @click="startSetup"
            >
              {{ setupLoading ? t('totp.setup') : t('totp.enable2fa') }}
            </button>
          </div>
        </template>
      </template>
    </template>

    <Modal :show="showDisableDialog" :title="t('totp.disable2fa')" @close="showDisableDialog = false">
      <div class="space-y-4">
        <p class="text-sm text-gray-600 dark:text-gray-300">
          {{ t('totp.disableHint') }}
        </p>
        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('login.password') }}</label>
          <input
            v-model="disablePassword"
            type="password"
            autocomplete="current-password"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
        </div>
        <div class="flex justify-end gap-2">
          <button
            class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700"
            @click="showDisableDialog = false"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            :disabled="disableLoading || !disablePassword"
            class="rounded bg-red-600 px-4 py-2 text-sm text-white hover:bg-red-700 disabled:opacity-50"
            @click="handleDisable"
          >
            {{ disableLoading ? t('totp.disabling') : t('totp.disableConfirm') }}
          </button>
        </div>
      </div>
    </Modal>
  </div>
</template>
