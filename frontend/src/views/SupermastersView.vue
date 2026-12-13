<script setup>
import { ref, onMounted } from 'vue'
import { supermastersApi } from '../api/index.js'
import { useToastStore } from '../stores/toast.js'
import AppLayout from '../components/AppLayout.vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import Modal from '../components/Modal.vue'
import FieldError from '../components/FieldError.vue'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const toast = useToastStore()
const masters = ref([])
const loading = ref(true)

const showCreate = ref(false)
const createLoading = ref(false)
const createIp = ref('')
const createNs = ref('')
const createAccount = ref('')
const createErrors = ref({})

const showDeleteDialog = ref(false)
const deletingMaster = ref(null)
const deleting = ref(false)

async function fetchMasters() {
  loading.value = true
  try {
    masters.value = await supermastersApi.list()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('supermasters.loadError') })
  } finally {
    loading.value = false
  }
}

onMounted(fetchMasters)

function openCreate() {
  createIp.value = ''
  createNs.value = ''
  createAccount.value = ''
  createErrors.value = {}
  showCreate.value = true
}

function validateCreate() {
  createErrors.value = {}
  if (!createIp.value.trim()) createErrors.value.ip = t('supermasters.ipRequired')
  if (!createNs.value.trim()) createErrors.value.nameserver = t('supermasters.nsRequired')
  return Object.keys(createErrors.value).length === 0
}

async function handleCreate() {
  if (!validateCreate()) return
  createLoading.value = true
  try {
    await supermastersApi.create({
      ip: createIp.value.trim(),
      nameserver: createNs.value.trim(),
      account: createAccount.value.trim()
    })
    toast.push({ type: 'success', text: t('supermasters.added') })
    showCreate.value = false
    await fetchMasters()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('users.createError') })
  } finally {
    createLoading.value = false
  }
}

function openDelete(m) {
  deletingMaster.value = m
  showDeleteDialog.value = true
}

async function handleDelete() {
  if (!deletingMaster.value) return
  deleting.value = true
  try {
    await supermastersApi.remove(deletingMaster.value.ip, deletingMaster.value.nameserver)
    toast.push({ type: 'success', text: t('supermasters.deleted') })
    showDeleteDialog.value = false
    await fetchMasters()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('records.deleteError') })
  } finally {
    deleting.value = false
  }
}
</script>

<template>
  <AppLayout>
    <div class="space-y-4">
      <div class="flex items-center justify-between">
        <h1 class="text-2xl font-bold">Supermasters</h1>
        <button
          class="rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700"
          @click="openCreate"
        >
          {{ t('common.add') }}
        </button>
      </div>

      <div v-if="loading">
        <LoadingSkeleton :rows="3" :cols="3" />
      </div>

      <div v-else-if="masters.length === 0" class="rounded-lg border border-dashed border-gray-300 p-8 text-center text-gray-500 dark:border-gray-600">
        {{ t('supermasters.noSupermasters') }}
      </div>

      <div v-else class="rounded-lg border border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800">
        <div class="overflow-x-auto">
          <table class="w-full text-left text-sm">
            <thead>
              <tr class="border-b border-gray-200 dark:border-gray-700">
                <th class="px-4 py-3 font-medium">IP / CIDR</th>
                <th class="px-4 py-3 font-medium">Nameserver</th>
                <th class="px-4 py-3 font-medium">Account</th>
                <th class="px-4 py-3 font-medium">{{ t('common.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="(m, i) in masters"
                :key="i"
                class="border-b border-gray-100 dark:border-gray-800"
              >
                <td class="px-4 py-2 font-mono text-sm">{{ m.ip }}</td>
                <td class="px-4 py-2">{{ m.nameserver }}</td>
                <td class="px-4 py-2 text-gray-500 dark:text-gray-400">{{ m.account || '-' }}</td>
                <td class="px-4 py-2">
                  <button
                    class="rounded px-2 py-1 text-sm text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-900/30"
                    @click="openDelete(m)"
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

    <Modal :show="showCreate" :title="t('supermasters.addTitle')" @close="showCreate = false">
      <form @submit.prevent="handleCreate" class="space-y-4">
        <div>
          <label class="mb-1 block text-sm font-medium">IP / CIDR</label>
          <input
            v-model="createIp"
            type="text"
            :placeholder="t('misc2.m_192_0_2_1_or_192_0_2_0_24')"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
          <FieldError :message="createErrors.ip" />
        </div>
        <div>
          <label class="mb-1 block text-sm font-medium">Nameserver (FQDN)</label>
          <input
            v-model="createNs"
            type="text"
            placeholder="ns1.example.org."
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
          <FieldError :message="createErrors.nameserver" />
        </div>
        <div>
          <label class="mb-1 block text-sm font-medium">Account</label>
          <input
            v-model="createAccount"
            type="text"
            :placeholder="t('supermasters.accountOptional')"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <button
            type="button"
            class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700"
            @click="showCreate = false"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            type="submit"
            :disabled="createLoading"
            class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
          >
            {{ createLoading ? t('common.adding') : t('common.add') }}
          </button>
        </div>
      </form>
    </Modal>

    <ConfirmDialog
      :show="showDeleteDialog"
      :title="t('supermasters.deleteConfirm')"
      :message="t('supermasters.deleteMessage', { ip: deletingMaster?.ip, ns: deletingMaster?.nameserver })"
      :confirm-text="t('common.delete')"
      :loading="deleting"
      @confirm="handleDelete"
      @cancel="showDeleteDialog = false"
    />
  </AppLayout>
</template>
