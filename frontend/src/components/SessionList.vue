<script setup>
import { ref, onMounted } from 'vue'
import { sessionsApi } from '../api/index.js'
import { useToastStore } from '../stores/toast.js'
import ConfirmDialog from './ConfirmDialog.vue'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const toast = useToastStore()

const sessions = ref([])
const currentFamilyId = ref('')
const loading = ref(true)

const showRevokeAllDialog = ref(false)
const showRevokeDialog = ref(false)
const revokingFamily = ref(null)
const revoking = ref(false)

async function fetchSessions() {
  loading.value = true
  try {
    const data = await sessionsApi.list()
    sessions.value = data.sessions || []
    currentFamilyId.value = data.current_family_id || ''
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('sessions.loadError') })
  } finally {
    loading.value = false
  }
}

onMounted(fetchSessions)

function truncateUA(ua) {
  if (!ua) return '-'
  return ua.length > 60 ? ua.substring(0, 57) + '...' : ua
}

function formatDate(iso) {
  if (!iso) return '-'
  return new Date(iso).toLocaleString('ru-RU')
}

function openRevokeAll() {
  showRevokeAllDialog.value = true
}

async function handleRevokeAll() {
  revoking.value = true
  try {
    const data = await sessionsApi.revokeOthers()
    toast.push({ type: 'success', text: t('sessions.revoked', { n: data.revoked }) })
    showRevokeAllDialog.value = false
    await fetchSessions()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('sessions.revokeError') })
  } finally {
    revoking.value = false
  }
}

function openRevoke(session) {
  revokingFamily.value = session
  showRevokeDialog.value = true
}

async function handleRevoke() {
  if (!revokingFamily.value) return
  revoking.value = true
  try {
    await sessionsApi.remove(revokingFamily.value.family_id)
    toast.push({ type: 'success', text: t('sessions.sessionEnded') })
    showRevokeDialog.value = false
    await fetchSessions()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('sessions.sessionEndError') })
  } finally {
    revoking.value = false
  }
}
</script>

<template>
  <div class="space-y-4">
    <div v-if="loading" class="text-sm text-gray-500 dark:text-gray-400">{{ t('common.loading') }}</div>

    <template v-else>
      <div class="flex items-center justify-between">
        <p class="text-sm text-gray-600 dark:text-gray-400">
          {{ t('misc.active_sessions', { n: sessions.length }) }}
        </p>
        <button
          v-if="sessions.length > 1"
          class="rounded border border-gray-300 px-3 py-1.5 text-sm text-gray-700 hover:bg-gray-100 dark:border-gray-600 dark:text-gray-300 dark:hover:bg-gray-700"
          @click="openRevokeAll"
        >
          {{ t('sessions.revokeAll') }}
        </button>
      </div>

      <div v-if="sessions.length === 0" class="rounded-lg border border-dashed border-gray-300 p-6 text-center text-sm text-gray-500 dark:border-gray-600">
        {{ t('sessions.noSessions') }}
      </div>

      <div v-else class="overflow-x-auto rounded-lg border border-gray-200 dark:border-gray-700">
        <table class="w-full text-left text-sm">
          <thead>
            <tr class="border-b border-gray-200 dark:border-gray-700">
              <th class="px-4 py-3 font-medium">{{ t('sessions.device') }}</th>
              <th class="px-4 py-3 font-medium">IP</th>
              <th class="px-4 py-3 font-medium">{{ t('sessions.created') }}</th>
              <th class="px-4 py-3 font-medium">{{ t('sessions.expires') }}</th>
              <th class="px-4 py-3 font-medium"></th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="s in sessions"
              :key="s.family_id"
              class="border-b border-gray-100 dark:border-gray-800"
            >
              <td class="max-w-[250px] truncate px-4 py-2 text-sm" :title="s.user_agent">
                {{ truncateUA(s.user_agent) }}
              </td>
              <td class="px-4 py-2 text-sm">{{ s.ip || '-' }}</td>
              <td class="px-4 py-2 text-sm">{{ formatDate(s.created_at) }}</td>
              <td class="px-4 py-2 text-sm">{{ formatDate(s.expires_at) }}</td>
              <td class="px-4 py-2">
                <span
                  v-if="s.current || s.family_id === currentFamilyId"
                  class="inline-flex items-center rounded-full bg-blue-100 px-2 py-0.5 text-xs font-medium text-blue-800 dark:bg-blue-900/30 dark:text-blue-400"
                >
                  {{ t('sessions.current') }}
                </span>
                <button
                  v-else
                  class="rounded px-2 py-1 text-sm text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-900/30"
                  @click="openRevoke(s)"
                >
                  {{ t('sessions.revoke') }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>

    <ConfirmDialog
      :show="showRevokeDialog"
      :title="t('sessions.revokeTitle')"
      :message="t('sessions.revokeMessage')"
      :confirm-text="t('sessions.revoke')"
      :loading="revoking"
      @confirm="handleRevoke"
      @cancel="showRevokeDialog = false"
    />

    <ConfirmDialog
      :show="showRevokeAllDialog"
      :title="t('sessions.revokeAllTitle')"
      :message="t('sessions.revokeAllMessage')"
      :confirm-text="t('sessions.revokeAllConfirm')"
      :loading="revoking"
      @confirm="handleRevokeAll"
      @cancel="showRevokeAllDialog = false"
    />
  </div>
</template>
