<script setup>
import { ref, onMounted } from 'vue'
import { apiTokensApi } from '../api/index.js'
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
const createName = ref('')
const createScope = ref('read')
const createExpiresDays = ref('')
const createErrors = ref({})

const createdToken = ref(null)

const showDeleteDialog = ref(false)
const deletingToken = ref(null)
const deleting = ref(false)

async function fetchTokens() {
  loading.value = true
  try {
    tokens.value = await apiTokensApi.list()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('tokens.createError') })
  } finally {
    loading.value = false
  }
}

onMounted(fetchTokens)

function openCreate() {
  createName.value = ''
  createScope.value = 'read'
  createExpiresDays.value = ''
  createErrors.value = {}
  createdToken.value = null
  showCreateModal.value = true
}

function validateCreate() {
  createErrors.value = {}
  if (!createName.value.trim()) createErrors.value.name = t('tokens.nameRequired')
  return Object.keys(createErrors.value).length === 0
}

async function handleCreate() {
  if (!validateCreate()) return
  createLoading.value = true
  try {
    const body = {
      name: createName.value.trim(),
      scopes: createScope.value
    }
    if (createExpiresDays.value) {
      body.expires_in_days = Number(createExpiresDays.value)
    }
    const data = await apiTokensApi.create(body)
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
    await apiTokensApi.remove(deletingToken.value.id)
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

function scopeLabel(scope) {
  const map = { read: t('common.read'), write: t('common.write'), admin: t('common.admin') }
  return map[scope] || scope
}
</script>

<template>
  <AppLayout>
    <div class="space-y-4">
      <div class="flex items-center justify-between">
        <h1 class="text-2xl font-bold">{{ t('nav.tokens') }}</h1>
        <div class="flex gap-2">
          <a
            href="/api/openapi.json"
            target="_blank"
            rel="noopener"
            class="rounded-lg border border-gray-300 px-4 py-2 text-sm font-medium hover:bg-gray-100 dark:border-gray-600 dark:hover:bg-gray-700"
          >
            {{ t('tokens.openapiSchema') }}
          </a>
          <button
            class="rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700"
            @click="openCreate"
          >
            {{ t('dyndns.create') }}
          </button>
        </div>
      </div>

      <div v-if="loading">
        <LoadingSkeleton :rows="3" :cols="4" />
      </div>

      <div v-else-if="tokens.length === 0" class="rounded-lg border border-dashed border-gray-300 p-8 text-center text-gray-500 dark:border-gray-600">
        {{ t('dyndns.noTokens') }}
      </div>

      <div v-else class="rounded-lg border border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800">
        <div class="overflow-x-auto">
          <table class="w-full text-left text-sm">
            <thead>
              <tr class="border-b border-gray-200 dark:border-gray-700">
                <th class="px-4 py-3 font-medium">{{ t('tokens.name') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('users.permissions') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('sessions.expires') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('tokens.lastUsed') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('users.createdAt') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('common.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="t in tokens"
                :key="t.id"
                class="border-b border-gray-100 dark:border-gray-800"
              >
                <td class="px-4 py-2 font-medium">{{ t.name }}</td>
                <td class="px-4 py-2">
                  <span class="inline-flex items-center rounded-full bg-gray-100 px-2 py-0.5 text-xs font-medium text-gray-800 dark:bg-gray-700 dark:text-gray-300">
                    {{ scopeLabel(t.scopes) }}
                  </span>
                </td>
                <td class="px-4 py-2 text-sm">{{ t.expires_at ? formatDate(t.expires_at) : t('tokens.neverExpires') }}</td>
                <td class="px-4 py-2 text-sm">{{ formatDate(t.last_used_at) }}</td>
                <td class="px-4 py-2 text-sm">{{ formatDate(t.created_at) }}</td>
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
    <Modal :show="showCreateModal" :title="t('tokens.createApiToken')" max-width="max-w-lg" @close="showCreateModal = false">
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
              <p class="mb-1 font-medium">{{ t('tokens.usageExample') }}</p>
              <code class="block overflow-x-auto text-xs text-gray-700 dark:text-gray-300">
                curl -H "Authorization: Bearer {{ createdToken.token }}" https://{{ typeof window !== 'undefined' ? window.location.host : 'panel.example.com' }}/api/zones
              </code>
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
            <label class="mb-1 block text-sm font-medium">{{ t('tokens.name') }}</label>
            <input
              v-model="createName"
              type="text"
              placeholder="CI/CD pipeline"
              class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
            />
            <p v-if="createErrors.name" class="mt-1 text-sm text-red-600">{{ createErrors.name }}</p>
          </div>
          <div>
            <label class="mb-1 block text-sm font-medium">{{ t('users.permissions') }}</label>
            <select
              v-model="createScope"
              class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
            >
              <option value="read">{{ t('tokens.scopeRead') }}</option>
              <option value="write">{{ t('tokens.scopeWrite') }}</option>
              <option value="admin">{{ t('tokens.scopeAdmin') }}</option>
            </select>
          </div>
          <div>
            <label class="mb-1 block text-sm font-medium">{{ t('tokens.expiresDays') }}</label>
            <input
              v-model="createExpiresDays"
              type="number"
              min="1"
              :placeholder="t('tokens.neverExpires')"
              class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
            />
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
      :title="t('tokens.deleteConfirm')"
      :message="t('dyndns.deleteMessage', { label: deletingToken?.name })"
      :confirm-text="t('common.delete')"
      :loading="deleting"
      @confirm="handleDelete"
      @cancel="showDeleteDialog = false"
    />
  </AppLayout>
</template>
