<script setup>
import { ref, onMounted } from 'vue'
import { templatesApi } from '../api/index.js'
import { useToastStore } from '../stores/toast.js'
import AppLayout from '../components/AppLayout.vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import TemplateFormModal from '../components/TemplateFormModal.vue'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const toast = useToastStore()
const templates = ref([])
const loading = ref(true)

const showForm = ref(false)
const editingTemplate = ref(null)

const showDeleteDialog = ref(false)
const deletingTemplate = ref(null)
const deleting = ref(false)

const showPreview = ref(false)
const previewZone = ref('')
const previewRecords = ref([])
const previewLoading = ref(false)
const previewTemplateId = ref(null)

async function fetchTemplates() {
  loading.value = true
  try {
    templates.value = await templatesApi.list()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('templates.loadError') })
  } finally {
    loading.value = false
  }
}

onMounted(fetchTemplates)

function openCreate() {
  editingTemplate.value = null
  showForm.value = true
}

function openEdit(t) {
  editingTemplate.value = { ...t }
  showForm.value = true
}

function openDelete(t) {
  deletingTemplate.value = t
  showDeleteDialog.value = true
}

async function handleDelete() {
  if (!deletingTemplate.value) return
  deleting.value = true
  try {
    await templatesApi.remove(deletingTemplate.value.id)
    toast.push({ type: 'success', text: t('templates.deleted') })
    showDeleteDialog.value = false
    await fetchTemplates()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('records.deleteError') })
  } finally {
    deleting.value = false
  }
}

function openPreview(t) {
  previewTemplateId.value = t.id
  previewZone.value = ''
  previewRecords.value = []
  showPreview.value = true
}

async function doPreview() {
  if (!previewZone.value.trim() || !previewTemplateId.value) return
  previewLoading.value = true
  try {
    const data = await templatesApi.preview(previewTemplateId.value, previewZone.value.trim())
    previewRecords.value = data.records || []
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('templates.previewError') })
  } finally {
    previewLoading.value = false
  }
}

function kindBadge(kind) {
  const map = {
    Native: 'bg-green-100 text-green-800 dark:bg-green-900/30 dark:text-green-400',
    Master: 'bg-blue-100 text-blue-800 dark:bg-blue-900/30 dark:text-blue-400',
    Slave: 'bg-orange-100 text-orange-800 dark:bg-orange-900/30 dark:text-orange-400'
  }
  return map[kind] || 'bg-gray-100 text-gray-800'
}
</script>

<template>
  <AppLayout>
    <div class="space-y-4">
      <div class="flex items-center justify-between">
        <h1 class="text-2xl font-bold">{{ t('templates.title') }}</h1>
        <button
          class="rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700"
          @click="openCreate"
        >
          {{ t('templates.create') }}
        </button>
      </div>

      <div v-if="loading">
        <LoadingSkeleton :rows="3" :cols="4" />
      </div>

      <div v-else-if="templates.length === 0" class="rounded-lg border border-dashed border-gray-300 p-8 text-center text-gray-500 dark:border-gray-600">
        {{ t('templates.noTemplates') }}
      </div>

      <div v-else class="space-y-3">
        <div
          v-for="t in templates"
          :key="t.id"
          class="rounded-lg border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-800"
        >
          <div class="flex items-start justify-between">
            <div>
              <div class="flex items-center gap-2">
                <h3 class="font-semibold">{{ t.name }}</h3>
                <span :class="['rounded-full px-2 py-0.5 text-xs font-medium', kindBadge(t.kind)]">{{ t.kind }}</span>
              </div>
              <p v-if="t.description" class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t.description }}</p>
              <div class="mt-2 flex flex-wrap gap-2 text-xs text-gray-500 dark:text-gray-400">
                <span>TTL: {{ t.default_ttl }}</span>
                <span>NS: {{ (t.nameservers || []).join(', ') }}</span>
                <span>{{ t('records.count', { n: (template.records || []).length }) }}</span>
              </div>
            </div>
            <div class="flex gap-1">
              <button
                class="rounded px-2 py-1 text-sm text-blue-600 hover:bg-blue-50 dark:text-blue-400 dark:hover:bg-blue-900/30"
                @click="openPreview(t)"
              >
                {{ t('templates.preview') }}
              </button>
              <button
                class="rounded px-2 py-1 text-sm text-blue-600 hover:bg-blue-50 dark:text-blue-400 dark:hover:bg-blue-900/30"
                @click="openEdit(t)"
              >
                {{ t('common.edit') }}
              </button>
              <button
                class="rounded px-2 py-1 text-sm text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-900/30"
                @click="openDelete(t)"
              >
                {{ t('common.delete') }}
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>

    <TemplateFormModal
      ref="formModal"
      :show="showForm"
      :template="editingTemplate"
      @close="showForm = false"
      @saved="fetchTemplates"
    />

    <ConfirmDialog
      :show="showDeleteDialog"
      :title="t('templates.deleteConfirm')"
      :message="t('templates.deleteMessage', { name: deletingTemplate?.name })"
      :confirm-text="t('common.delete')"
      :loading="deleting"
      @confirm="handleDelete"
      @cancel="showDeleteDialog = false"
    />

    <!-- Preview Modal -->
    <Teleport to="body">
      <div
        v-if="showPreview"
        class="fixed inset-0 z-50 flex items-center justify-center p-4"
        @click.self="showPreview = false"
      >
        <div class="fixed inset-0 bg-black/50" @click="showPreview = false" />
        <div class="relative z-10 w-full max-w-2xl rounded-lg bg-white p-6 shadow-xl dark:bg-gray-800">
          <div class="mb-4 flex items-center justify-between">
            <h3 class="text-lg font-semibold">{{ t('templates.previewTitle') }}</h3>
            <button class="text-gray-400 hover:text-gray-600 dark:hover:text-gray-300" @click="showPreview = false">&times;</button>
          </div>
          <div class="mb-4 flex gap-2">
            <input
              v-model="previewZone"
              type="text"
              :placeholder="t('templates.previewZoneHint')"
              class="flex-1 rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
              @keyup.enter="doPreview"
            />
            <button
              :disabled="!previewZone.trim() || previewLoading"
              class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
              @click="doPreview"
            >
              {{ previewLoading ? t('common.loading') : t('templates.previewShow') }}
            </button>
          </div>
          <div v-if="previewRecords.length" class="overflow-x-auto">
            <table class="w-full text-left text-sm">
              <thead>
                <tr class="border-b border-gray-200 dark:border-gray-700">
                  <th class="px-3 py-2 font-medium">{{ t('tokens.name') }}</th>
                  <th class="px-3 py-2 font-medium">{{ t('zones.kind') }}</th>
                  <th class="px-3 py-2 font-medium">TTL</th>
                  <th class="px-3 py-2 font-medium">{{ t('monitor.value') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(r, i) in previewRecords" :key="i" class="border-b border-gray-100 dark:border-gray-800">
                  <td class="px-3 py-2 font-mono text-xs">{{ r.name }}</td>
                  <td class="px-3 py-2">{{ r.type }}</td>
                  <td class="px-3 py-2">{{ r.ttl }}</td>
                  <td class="max-w-xs truncate px-3 py-2 font-mono text-xs">{{ r.content }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </Teleport>
  </AppLayout>
</template>
