<script setup>
import { ref, onMounted } from 'vue'
import { tsigApi } from '../api/index.js'
import { useToastStore } from '../stores/toast.js'
import AppLayout from '../components/AppLayout.vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import Modal from '../components/Modal.vue'
import FieldError from '../components/FieldError.vue'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const toast = useToastStore()
const keys = ref([])
const loading = ref(true)

const showForm = ref(false)
const formLoading = ref(false)
const editingId = ref(null)
const formName = ref('')
const formAlgorithm = ref('hmac-sha256')
const formKey = ref('')
const formErrors = ref({})

const algorithms = [
  'hmac-md5',
  'hmac-sha1',
  'hmac-sha224',
  'hmac-sha256',
  'hmac-sha384',
  'hmac-sha512'
]

const showDeleteDialog = ref(false)
const deletingKey = ref(null)
const deleting = ref(false)

const createdKey = ref(null)

async function fetchKeys() {
  loading.value = true
  try {
    keys.value = await tsigApi.list()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('tsig.loadError') })
  } finally {
    loading.value = false
  }
}

onMounted(fetchKeys)

function openCreate() {
  editingId.value = null
  formName.value = ''
  formAlgorithm.value = 'hmac-sha256'
  formKey.value = ''
  formErrors.value = {}
  createdKey.value = null
  showForm.value = true
}

function openEdit(k) {
  editingId.value = k.id
  formName.value = k.name
  formAlgorithm.value = k.algorithm
  formKey.value = ''
  formErrors.value = {}
  createdKey.value = null
  showForm.value = true
}

function validateForm() {
  formErrors.value = {}
  if (!formName.value.trim()) formErrors.value.name = t('tokens.nameRequired')
  return Object.keys(formErrors.value).length === 0
}

async function handleSave() {
  if (!validateForm()) return
  formLoading.value = true
  try {
    const body = {
      name: formName.value.trim(),
      algorithm: formAlgorithm.value
    }
    if (formKey.value) body.key = formKey.value
    if (editingId.value) {
      await tsigApi.update(editingId.value, body)
      toast.push({ type: 'success', text: t('tsig.updated') })
      showForm.value = false
      await fetchKeys()
    } else {
      const result = await tsigApi.create(body)
      createdKey.value = result
      toast.push({ type: 'success', text: t('tsig.created') })
      await fetchKeys()
    }
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('tsig.saveError') })
  } finally {
    formLoading.value = false
  }
}

function openDelete(k) {
  deletingKey.value = k
  showDeleteDialog.value = true
}

async function handleDelete() {
  if (!deletingKey.value) return
  deleting.value = true
  try {
    await tsigApi.remove(deletingKey.value.id)
    toast.push({ type: 'success', text: t('tsig.deleted') })
    showDeleteDialog.value = false
    await fetchKeys()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('tsig.deleteError') })
  } finally {
    deleting.value = false
  }
}

function copyKey() {
  if (createdKey.value?.key) {
    navigator.clipboard.writeText(createdKey.value.key)
    toast.push({ type: 'success', text: t('tsig.copied') })
  }
}
</script>

<template>
  <AppLayout>
    <div class="space-y-4">
      <div class="flex items-center justify-between">
        <h1 class="text-2xl font-bold">{{ t('nav.tsig') }}</h1>
        <button
          class="rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700"
          @click="openCreate"
        >
          {{ t('tsig.create') }}
        </button>
      </div>

      <div v-if="loading">
        <LoadingSkeleton :rows="3" :cols="3" />
      </div>

      <div v-else-if="keys.length === 0" class="rounded-lg border border-dashed border-gray-300 p-8 text-center text-gray-500 dark:border-gray-600">
        {{ t('tsig.noKeys') }}
      </div>

      <div v-else class="rounded-lg border border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800">
        <div class="overflow-x-auto">
          <table class="w-full text-left text-sm">
            <thead>
              <tr class="border-b border-gray-200 dark:border-gray-700">
                <th class="px-4 py-3 font-medium">{{ t('tokens.name') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('dnssec.algorithm') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('common.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="k in keys"
                :key="k.id"
                class="border-b border-gray-100 dark:border-gray-800"
              >
                <td class="px-4 py-2 font-medium">{{ k.name }}</td>
                <td class="px-4 py-2 text-sm text-gray-600 dark:text-gray-400">{{ k.algorithm }}</td>
                <td class="px-4 py-2">
                  <div class="flex gap-1">
                    <button
                      class="rounded px-2 py-1 text-sm text-blue-600 hover:bg-blue-50 dark:text-blue-400 dark:hover:bg-blue-900/30"
                      @click="openEdit(k)"
                    >
                      {{ t('common.edit') }}
                    </button>
                    <button
                      class="rounded px-2 py-1 text-sm text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-900/30"
                      @click="openDelete(k)"
                    >
                      {{ t('common.delete') }}
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <!-- Form Modal -->
    <Modal :show="showForm" :title="editingId ? t('tsig.editTitle') : t('tsig.createTitle')" @close="showForm = false">
      <form @submit.prevent="handleSave" class="space-y-4">
        <div v-if="createdKey" class="rounded-lg border border-yellow-300 bg-yellow-50 p-4 dark:border-yellow-700 dark:bg-yellow-900/30">
          <p class="mb-2 text-sm font-medium text-yellow-800 dark:text-yellow-300">
            {{ t('tsig.keyCreatedNotice') }}
          </p>
          <div class="flex gap-2">
            <code class="flex-1 overflow-x-auto rounded bg-white px-3 py-2 text-sm dark:bg-gray-700">{{ createdKey.key }}</code>
            <button
              type="button"
              class="shrink-0 rounded bg-gray-200 px-3 py-2 text-sm hover:bg-gray-300 dark:bg-gray-600 dark:hover:bg-gray-500"
              @click="copyKey"
            >
              {{ t('common.copy') }}
            </button>
          </div>
        </div>

        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('tokens.name') }}</label>
          <input
            v-model="formName"
            type="text"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
          <FieldError :message="formErrors.name" />
        </div>

        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('dnssec.algorithm') }}</label>
          <select
            v-model="formAlgorithm"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          >
            <option v-for="a in algorithms" :key="a" :value="a">{{ a }}</option>
          </select>
        </div>

        <div v-if="!editingId">
          <label class="mb-1 block text-sm font-medium">{{ t('tsig.keyOptional') }}</label>
          <input
            v-model="formKey"
            type="text"
            :placeholder="t('tsig.keyPlaceholder')"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('tsig.keyAutoHint') }}
          </p>
        </div>

        <div class="flex justify-end gap-2 pt-2">
          <button
            type="button"
            class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700"
            @click="showForm = false"
          >
            {{ createdKey ? t('common.close') : t('common.cancel') }}
          </button>
          <button
            v-if="!createdKey"
            type="submit"
            :disabled="formLoading"
            class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
          >
            {{ formLoading ? t('common.saving') : t('common.save') }}
          </button>
        </div>
      </form>
    </Modal>

    <ConfirmDialog
      :show="showDeleteDialog"
      :title="t('tsig.deleteConfirm')"
      :message="t('tsig.deleteMessage', { name: deletingKey?.name })"
      :confirm-text="t('common.delete')"
      :loading="deleting"
      @confirm="handleDelete"
      @cancel="showDeleteDialog = false"
    />
  </AppLayout>
</template>
