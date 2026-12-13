<script setup>
import { ref, onMounted, watch, computed } from 'vue'
import { auditApi } from '../api/index.js'
import { useToastStore } from '../stores/toast.js'
import { useAuthStore } from '../stores/auth.js'
import AppLayout from '../components/AppLayout.vue'
import Pagination from '../components/Pagination.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const toast = useToastStore()
const auth = useAuthStore()

const items = ref([])
const total = ref(0)
const page = ref(1)
const pages = ref(1)
const loading = ref(true)
const limit = 50

const user = ref('')
const zone = ref('')
const action = ref('')
const from = ref('')
const to = ref('')
const expandedId = ref(null)

const showRollbackDialog = ref(false)
const rollbackItem = ref(null)
const rollingBack = ref(false)
const rollbackForced = ref(false)

const hardcodedActions = [
  { value: '', label: t('records.all') },
  { value: 'zone.create', label: t('audit.actionZoneCreate') },
  { value: 'zone.update', label: t('audit.actionZoneUpdate') },
  { value: 'zone.delete', label: t('audit.actionZoneDelete') },
  { value: 'record.create', label: t('audit.actionRecordCreate') },
  { value: 'record.update', label: t('audit.actionRecordUpdate') },
  { value: 'record.delete', label: t('audit.actionRecordDelete') },
  { value: 'auth.login', label: t('audit.actionLogin') },
  { value: 'auth.logout', label: t('audit.actionLogout') },
  { value: 'auth.login_failed', label: t('audit.actionLoginFailed') },
  { value: 'auth.refresh_reuse', label: t('audit.actionRefreshReuse') },
  { value: 'user.create', label: t('audit.actionUserCreate') },
  { value: 'user.update', label: t('audit.actionUserUpdate') },
  { value: 'user.delete', label: t('audit.actionUserDelete') },
  { value: 'user.reset_password', label: t('users.resetPassword') }
]

const actionOptions = ref([...hardcodedActions])
const actionLabels = ref(Object.fromEntries(hardcodedActions.map((o) => [o.value, o.label])))

async function fetchActionOptions() {
  try {
    const data = await auditApi.actions()
    if (data.actions && data.actions.length) {
      actionOptions.value = [{ value: '', label: t('records.all') }, ...data.actions]
      actionLabels.value = Object.fromEntries(data.actions.map((o) => [o.value, o.label]))
    }
  } catch {
    actionOptions.value = [...hardcodedActions]
    actionLabels.value = Object.fromEntries(hardcodedActions.map((o) => [o.value, o.label]))
  }
}

function actionColor(item) {
  if (item.status === 'failure') return 'bg-red-100 text-red-800 dark:bg-red-900/30 dark:text-red-400'
  if (item.action?.includes('delete')) return 'bg-red-100 text-red-700 dark:bg-red-900/20 dark:text-red-400'
  if (item.action?.includes('create')) return 'bg-green-100 text-green-700 dark:bg-green-900/20 dark:text-green-400'
  if (item.action?.includes('login')) return 'bg-blue-100 text-blue-700 dark:bg-blue-900/20 dark:text-blue-400'
  return 'bg-gray-100 text-gray-700 dark:bg-gray-700 dark:text-gray-300'
}

function formatTime(ts) {
  if (!ts) return '-'
  return new Date(ts).toLocaleString('ru-RU')
}

function prettyJson(str) {
  if (!str) return '-'
  try {
    return JSON.stringify(JSON.parse(str), null, 2)
  } catch {
    return str
  }
}

async function fetchAudit() {
  loading.value = true
  try {
    const params = {
      page: page.value,
      limit
    }
    if (user.value) params.user = user.value
    if (zone.value) params.zone = zone.value
    if (action.value) params.action = action.value
    if (from.value) params.from = from.value
    if (to.value) params.to = to.value

    const data = await auditApi.list(params)
    items.value = data.items || []
    total.value = data.total || 0
    pages.value = data.pages || 1
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('audit.loadError') })
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  fetchAudit()
  fetchActionOptions()
})

let filterTimeout = null
watch([user, zone, action, from, to], () => {
  page.value = 1
  clearTimeout(filterTimeout)
  filterTimeout = setTimeout(fetchAudit, 300)
})

watch(page, fetchAudit)

function toggleExpand(id) {
  expandedId.value = expandedId.value === id ? null : id
}

const ROLLBACK_ACTIONS = ['record.create', 'record.update', 'record.delete', 'zone.metadata.update', 'zone.metadata.delete']

function canRollback(item) {
  if (!auth.isAdmin) return false
  if (!ROLLBACK_ACTIONS.includes(item.action)) return false
  return !!(item.old_value || item.new_value)
}

function openRollback(item) {
  rollbackItem.value = item
  rollbackForced.value = false
  showRollbackDialog.value = true
}

async function handleRollback() {
  if (!rollbackItem.value) return
  rollingBack.value = true
  try {
    await auditApi.rollback(rollbackItem.value.id, rollbackForced.value)
    toast.push({ type: 'success', text: t('audit.rolledBack') })
    showRollbackDialog.value = false
    await fetchAudit()
  } catch (e) {
    const status = e.response?.status
    const msg = e.response?.data?.error || t('audit.rollbackError')
    if (status === 409) {
      showRollbackDialog.value = false
      rollbackForced.value = true
      showRollbackDialog.value = true
      toast.push({ type: 'warning', text: t('misc2.m_msg_retry_with_a_forced_rollba', { msg: msg }) })
    } else {
      toast.push({ type: 'error', text: msg })
    }
  } finally {
    rollingBack.value = false
  }
}
</script>

<template>
  <AppLayout>
    <div class="space-y-4">
      <h1 class="text-2xl font-bold">{{ t('nav.audit') }}</h1>

      <div class="flex flex-wrap gap-3">
        <input
          v-model="user"
          type="text"
          :placeholder="t('common.user')"
          class="rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-800 dark:text-gray-100"
        />
        <input
          v-model="zone"
          type="text"
          :placeholder="t('audit.zone')"
          class="rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-800 dark:text-gray-100"
        />
        <select
          v-model="action"
          class="rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-800 dark:text-gray-100"
        >
          <option v-for="opt in actionOptions" :key="opt.value" :value="opt.value">{{ opt.label }}</option>
        </select>
        <input
          v-model="from"
          type="date"
          class="rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-800 dark:text-gray-100"
        />
        <input
          v-model="to"
          type="date"
          class="rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-800 dark:text-gray-100"
        />
      </div>

      <div class="rounded-lg border border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800">
        <div class="overflow-x-auto">
          <table class="w-full text-left text-sm">
            <thead>
              <tr class="border-b border-gray-200 dark:border-gray-700">
                <th class="px-4 py-3 font-medium">{{ t('audit.time') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('common.user') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('bulk.action') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('audit.zone') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('common.write') }}</th>
                <th class="px-4 py-3 font-medium">IP</th>
                <th class="px-4 py-3 font-medium"></th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="loading">
                <td colspan="7" class="px-4 py-8 text-center text-gray-500">{{ t('common.loading') }}</td>
              </tr>
              <tr v-else-if="items.length === 0">
                <td colspan="7" class="px-4 py-8 text-center text-gray-500">{{ t('records.noRecords') }}</td>
              </tr>
              <template v-for="item in items" :key="item.id">
                <tr class="border-b border-gray-100 dark:border-gray-800">
                  <td class="px-4 py-2 text-sm whitespace-nowrap">{{ formatTime(item.created_at) }}</td>
                  <td class="px-4 py-2">{{ item.username }}</td>
                  <td class="px-4 py-2">
                    <span :class="['rounded-full px-2 py-0.5 text-xs font-medium', actionColor(item)]">
                      {{ actionLabels[item.action] || item.action }}
                    </span>
                  </td>
                  <td class="px-4 py-2 text-sm">{{ item.zone || '-' }}</td>
                  <td class="px-4 py-2 text-sm">
                    <span v-if="item.record_name">{{ item.record_name }} ({{ item.record_type }})</span>
                    <span v-else>-</span>
                  </td>
                  <td class="px-4 py-2 text-sm">{{ item.ip || '-' }}</td>
                  <td class="px-4 py-2">
                    <button
                      class="text-xs text-blue-600 hover:underline dark:text-blue-400"
                      @click="toggleExpand(item.id)"
                    >
                      {{ expandedId === item.id ? t('audit.hide') : t('audit.details') }}
                    </button>
                  </td>
                </tr>
                <tr v-if="expandedId === item.id">
                  <td colspan="7" class="bg-gray-50 px-4 py-4 dark:bg-gray-900/50">
                    <div class="grid gap-4 md:grid-cols-2">
                      <div>
                        <div class="mb-1 text-xs font-medium text-gray-500">{{ t('audit.oldValue') }}</div>
                        <pre class="max-h-48 overflow-auto rounded bg-red-50 p-3 text-xs dark:bg-red-900/20">{{ prettyJson(item.old_value) }}</pre>
                      </div>
                      <div>
                        <div class="mb-1 text-xs font-medium text-gray-500">{{ t('audit.newValue') }}</div>
                        <pre class="max-h-48 overflow-auto rounded bg-green-50 p-3 text-xs dark:bg-green-900/20">{{ prettyJson(item.new_value) }}</pre>
                      </div>
                    </div>
                    <div v-if="item.details" class="mt-2 text-xs text-red-600 dark:text-red-400">
                      {{ item.details }}
                    </div>
                    <div v-if="canRollback(item)" class="mt-3">
                      <button
                        class="rounded bg-orange-600 px-3 py-1.5 text-sm text-white hover:bg-orange-700"
                        @click="openRollback(item)"
                      >
                        {{ t('common.rollbackChange') }}
                      </button>
                    </div>
                  </td>
                </tr>
              </template>
            </tbody>
          </table>
        </div>
      </div>

      <Pagination v-model:current-page="page" :total-pages="pages" />
    </div>

    <ConfirmDialog
      :show="showRollbackDialog"
      :title="rollbackForced ? t('audit.rollbackForcedTitle') : t('audit.rollbackTitle')"
      :message="rollbackForced ? t('audit.rollbackForcedMessage') : t('audit.rollbackMessage')"
      :confirm-text="rollbackForced ? t('audit.rollbackForcedConfirm') : t('common.rollback')"
      :loading="rollingBack"
      @confirm="handleRollback"
      @cancel="showRollbackDialog = false"
    />
  </AppLayout>
</template>
