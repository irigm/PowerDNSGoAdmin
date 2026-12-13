<script setup>
import { ref, onMounted, computed } from 'vue'
import { dyndnsApi } from '../api/index.js'
import { useToastStore } from '../stores/toast.js'
import AppLayout from '../components/AppLayout.vue'
import Modal from '../components/Modal.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const toast = useToastStore()

const tokens = ref([])
const loading = ref(true)

const showCreateModal = ref(false)
const createLoading = ref(false)
const createLabel = ref('')
const createZone = ref('')
const createRecordName = ref('')
const createAllowedTypes = ref('A,AAAA')
const createAllowOffline = ref(true)
const createUpdatePtr = ref(true)
const createErrors = ref({})

const createdToken = ref(null)

const showDeleteDialog = ref(false)
const deletingToken = ref(null)
const deleting = ref(false)

const panelOrigin = computed(() => {
  if (typeof window !== 'undefined') {
    return window.location.origin
  }
  return 'https://panel.example.com'
})

async function fetchTokens() {
  loading.value = true
  try {
    tokens.value = await dyndnsApi.list()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('tokens.createError') })
  } finally {
    loading.value = false
  }
}

onMounted(fetchTokens)

function openCreate() {
  createLabel.value = ''
  createZone.value = ''
  createRecordName.value = ''
  createAllowedTypes.value = 'A,AAAA'
  createAllowOffline.value = true
  createUpdatePtr.value = true
  createErrors.value = {}
  createdToken.value = null
  showCreateModal.value = true
}

function validateCreate() {
  createErrors.value = {}
  if (!createLabel.value.trim()) createErrors.value.label = t('dyndns.labelRequired')
  if (!createZone.value.trim()) createErrors.value.zone = t('dyndns.zoneRequired')
  return Object.keys(createErrors.value).length === 0
}

async function handleCreate() {
  if (!validateCreate()) return
  createLoading.value = true
  try {
    const data = await dyndnsApi.create({
      label: createLabel.value.trim(),
      zone: createZone.value.trim(),
      record_name: createRecordName.value.trim() || undefined,
      allowed_types: createAllowedTypes.value.trim() || undefined,
      allow_offline: createAllowOffline.value,
      update_ptr: createUpdatePtr.value
    })
    createdToken.value = data
    toast.push({ type: 'success', text: t('dyndns.created') })
    await fetchTokens()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('dyndns.createError') })
  } finally {
    createLoading.value = false
  }
}

function openDelete(token) {
  deletingToken.value = token
  showDeleteDialog.value = true
}

async function handleDelete() {
  if (!deletingToken.value) return
  deleting.value = true
  try {
    await dyndnsApi.remove(deletingToken.value.id)
    toast.push({ type: 'success', text: t('dyndns.deleted') })
    showDeleteDialog.value = false
    await fetchTokens()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('records.deleteError') })
  } finally {
    deleting.value = false
  }
}

function copyToken() {
  if (createdToken.value?.token) {
    navigator.clipboard.writeText(createdToken.value.token)
    toast.push({ type: 'success', text: t('dyndns.copied') })
  }
}

function formatDate(iso) {
  if (!iso) return '-'
  return new Date(iso).toLocaleString('ru-RU')
}
</script>

<template>
  <AppLayout>
    <div class="space-y-4">
      <div class="flex items-center justify-between">
        <h1 class="text-2xl font-bold">{{ t('dyndns.title') }}</h1>
        <button
          class="rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700"
          @click="openCreate"
        >
          {{ t('dyndns.create') }}
        </button>
      </div>

      <div v-if="loading">
        <LoadingSkeleton :rows="3" :cols="5" />
      </div>

      <div v-else-if="tokens.length === 0" class="rounded-lg border border-dashed border-gray-300 p-8 text-center text-gray-500 dark:border-gray-600">
        {{ t('dyndns.noTokens') }}
      </div>

      <div v-else class="rounded-lg border border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800">
        <div class="overflow-x-auto">
          <table class="w-full text-left text-sm">
            <thead>
              <tr class="border-b border-gray-200 dark:border-gray-700">
                <th class="px-4 py-3 font-medium">{{ t('dyndns.label') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('audit.zone') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('common.write') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('misc2.m_types') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('misc2.m_last_ip') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('misc2.m_last_used') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('common.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="t in tokens"
                :key="t.id"
                class="border-b border-gray-100 dark:border-gray-800"
              >
                <td class="px-4 py-2 font-medium">{{ t.label }}</td>
                <td class="px-4 py-2 text-sm font-mono">{{ t.zone }}</td>
                <td class="px-4 py-2 text-sm font-mono">{{ t.record_name || '*' }}</td>
                <td class="px-4 py-2 text-sm">{{ t.allowed_types }}</td>
                <td class="px-4 py-2 text-sm font-mono">{{ t.last_ip || '-' }}</td>
                <td class="px-4 py-2 text-sm">{{ formatDate(t.last_used_at) }}</td>
                <td class="px-4 py-2">
                  <button
                    class="rounded px-2 py-1 text-sm text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-900/30"
                    @click="openDelete(t)"
                  >
                    {{ t('common.delete') }}
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <!-- Create Modal -->
    <Modal :show="showCreateModal" :title="t('dyndns.createTitle')" max-width="max-w-lg" @close="showCreateModal = false">
      <form @submit.prevent="handleCreate" class="space-y-4">
        <template v-if="createdToken">
          <div class="rounded-lg border border-yellow-300 bg-yellow-50 p-4 dark:border-yellow-700 dark:bg-yellow-900/30">
            <p class="mb-2 text-sm font-medium text-yellow-800 dark:text-yellow-300">
              {{ t('tokens.tokenShownOnce') }}
            </p>
            <div class="mb-3">
              <code class="block overflow-x-auto rounded bg-white px-3 py-2 text-sm dark:bg-gray-700">{{ createdToken.token }}</code>
              <button
                type="button"
                class="mt-2 rounded bg-gray-200 px-3 py-1.5 text-sm hover:bg-gray-300 dark:bg-gray-600 dark:hover:bg-gray-500"
                @click="copyToken"
              >
                {{ t('dyndns.copyToken') }}
              </button>
            </div>
            <div class="rounded bg-white p-3 text-sm dark:bg-gray-700">
              <p class="mb-1 font-medium">{{ t('dyndns.routerExample') }}</p>
              <code class="block overflow-x-auto text-xs text-gray-700 dark:text-gray-300">
                https://{{ panelOrigin }}/nic/update?hostname={{ createdToken.record_name || createdToken.zone }}&amp;myip=%i
              </code>
              <p class="mt-2 text-xs text-gray-500 dark:text-gray-400">
                {{ t('dyndns.authHint') }}
              </p>
            </div>
          </div>
          <div class="flex justify-end">
            <button
              type="button"
              class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700"
              @click="showCreateModal = false"
            >
              {{ t('common.close') }}
            </button>
          </div>
        </template>

        <template v-else>
          <div>
            <label class="mb-1 block text-sm font-medium">{{ t('dyndns.label') }}</label>
            <input
              v-model="createLabel"
              type="text"
              :placeholder="t('misc2.m_tp_link_router')"
              class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
            />
            <p v-if="createErrors.label" class="mt-1 text-sm text-red-600">{{ createErrors.label }}</p>
          </div>
          <div>
            <label class="mb-1 block text-sm font-medium">{{ t('audit.zone') }}</label>
            <input
              v-model="createZone"
              type="text"
              placeholder="example.org."
              class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
            />
            <p v-if="createErrors.zone" class="mt-1 text-sm text-red-600">{{ createErrors.zone }}</p>
          </div>
          <div>
            <label class="mb-1 block text-sm font-medium">{{ t('dyndns.recordName') }}</label>
            <input
              v-model="createRecordName"
              type="text"
              placeholder="home.example.org."
              class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
            />
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('dyndns.recordNameHint') }}</p>
          </div>
          <div>
            <label class="mb-1 block text-sm font-medium">{{ t('dyndns.allowedTypes') }}</label>
            <input
              v-model="createAllowedTypes"
              type="text"
              class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
            />
          </div>
          <div class="flex items-center gap-4">
            <label class="flex items-center gap-2 text-sm">
              <input v-model="createAllowOffline" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-blue-600" />
              {{ t('dyndns.allowOffline') }}
            </label>
            <label class="flex items-center gap-2 text-sm">
              <input v-model="createUpdatePtr" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-blue-600" />
              {{ t('dyndns.updatePtr') }}
            </label>
          </div>
          <div class="flex justify-end gap-2 pt-2">
            <button
              type="button"
              class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700"
              @click="showCreateModal = false"
            >
              {{ t('common.cancel') }}
            </button>
            <button
              type="submit"
              :disabled="createLoading"
              class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
            >
              {{ createLoading ? t('common.creating') : t('common.create') }}
            </button>
          </div>
        </template>
      </form>
    </Modal>

    <ConfirmDialog
      :show="showDeleteDialog"
      :title="t('dyndns.deleteConfirm')"
      :message="t('dyndns.deleteMessage', { label: deletingToken?.label })"
      :confirm-text="t('common.delete')"
      :loading="deleting"
      @confirm="handleDelete"
      @cancel="showDeleteDialog = false"
    />
  </AppLayout>
</template>
