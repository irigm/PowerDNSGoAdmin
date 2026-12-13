<script setup>
import { ref, computed, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { zonesApi, recordsApi, zoneOpsApi, templatesApi } from '../api/index.js'
import { useToastStore } from '../stores/toast.js'
import { useCapabilitiesStore } from '../stores/capabilities.js'
import { useAuthStore } from '../stores/auth.js'
import AppLayout from '../components/AppLayout.vue'
import RecordTable from '../components/RecordTable.vue'
import RecordFormModal from '../components/RecordFormModal.vue'
import MetadataEditor from '../components/MetadataEditor.vue'
import DnssecPanel from '../components/DnssecPanel.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import Modal from '../components/Modal.vue'
import CommentsModal from '../components/CommentsModal.vue'
import BulkRecordsModal from '../components/BulkRecordsModal.vue'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const route = useRoute()
const router = useRouter()
const toast = useToastStore()
const caps = useCapabilitiesStore()
const auth = useAuthStore()

const zoneId = computed(() => route.params.zoneId)
const zone = ref(null)
const records = ref([])
const comments = ref([])
const loading = ref(true)

const activeTab = ref('records')

const showRecordModal = ref(false)
const editingRecord = ref(null)
const editMode = ref(false)

const showSettingsModal = ref(false)
const settingsKind = ref('')
const settingsMasters = ref('')
const settingsAccount = ref('')
const savingSettings = ref(false)

const showRetrieveDialog = ref(false)
const retrievePrimary = ref('')
const retrieving = ref(false)

const showApplyTemplate = ref(false)
const applyTemplateId = ref('')
const applyTemplateList = ref([])
const applyLoading = ref(false)
const applyResult = ref(null)
const loadingTemplates = ref(false)

const showCommentsModal = ref(false)
const commentsRecord = ref(null)

const showBulkModal = ref(false)
const bulkActionMode = ref('import')
const bulkActionType = ref('')
const bulkSelectedRecords = ref([])

const showBulkDeleteDialog = ref(false)
const bulkDeleteRecords = ref([])
const bulkDeleting = ref(false)

const highlightedName = computed(() => route.query.name || '')
const highlightedType = computed(() => route.query.type || '')

async function fetchZone() {
  loading.value = true
  try {
    const data = await zonesApi.get(zoneId.value)
    zone.value = data.zone
    records.value = data.records || []
    comments.value = data.comments || []
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('misc2.m_failed_to_load_the_zone') })
    router.push('/')
  } finally {
    loading.value = false
  }
}

onMounted(fetchZone)
watch(() => route.params.zoneId, fetchZone)

const isSlave = computed(() => zone.value?.kind === 'Slave')
const isMasterOrNative = computed(() => zone.value?.kind === 'Master' || zone.value?.kind === 'Native')

function openAddRecord() {
  editingRecord.value = null
  editMode.value = false
  showRecordModal.value = true
}

function openEditRecord(rec) {
  editingRecord.value = { ...rec }
  editMode.value = true
  showRecordModal.value = true
}

async function handleRecordSubmit(data) {
  try {
    if (editMode.value && editingRecord.value) {
      await recordsApi.update(zoneId.value, editingRecord.value, data)
      toast.push({ type: 'success', text: t('records.updated') })
    } else {
      await recordsApi.add(zoneId.value, data)
      toast.push({ type: 'success', text: t('records.added') })
    }
    showRecordModal.value = false
    await fetchZone()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('records.saveError') })
  }
}

function openSettings() {
  settingsKind.value = zone.value?.kind || 'Native'
  settingsMasters.value = (zone.value?.masters || []).join(', ')
  settingsAccount.value = zone.value?.account || ''
  showSettingsModal.value = true
}

async function saveSettings() {
  savingSettings.value = true
  try {
    const body = { kind: settingsKind.value }
    if (settingsKind.value === 'Slave') {
      body.masters = settingsMasters.value.split(',').map((s) => s.trim()).filter(Boolean)
    }
    body.account = settingsAccount.value
    await zonesApi.update(zoneId.value, body)
    toast.push({ type: 'success', text: t('zones.settingsSaved') })
    showSettingsModal.value = false
    await fetchZone()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('records.saveError') })
  } finally {
    savingSettings.value = false
  }
}

async function handleNotify() {
  try {
    await zoneOpsApi.notify(zoneId.value)
    toast.push({ type: 'success', text: t('zone.notifySent') })
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('zone.notifyError') })
  }
}

function openRetrieve() {
  retrievePrimary.value = ''
  showRetrieveDialog.value = true
}

async function handleRetrieve() {
  retrieving.value = true
  try {
    await zoneOpsApi.axfrRetrieve(zoneId.value, retrievePrimary.value || undefined)
    toast.push({ type: 'success', text: t('zone.retrieveDone') })
    showRetrieveDialog.value = false
    await fetchZone()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('zone.retrieveError') })
  } finally {
    retrieving.value = false
  }
}

async function handleRectify() {
  try {
    await zoneOpsApi.rectify(zoneId.value)
    toast.push({ type: 'success', text: t('zone.rectifyDone') })
    await fetchZone()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('zone.rectifyError') })
  }
}

async function handleExport() {
  try {
    await zoneOpsApi.exportZone(zoneId.value)
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('zone.exportError') })
  }
}

async function openApplyTemplate() {
  applyTemplateId.value = ''
  applyResult.value = null
  showApplyTemplate.value = true
  loadingTemplates.value = true
  try {
    applyTemplateList.value = await templatesApi.list()
  } catch {
    applyTemplateList.value = []
  } finally {
    loadingTemplates.value = false
  }
}

async function handleApplyTemplate() {
  if (!applyTemplateId.value) return
  applyLoading.value = true
  try {
    const result = await zoneOpsApi.applyTemplate(zoneId.value, Number(applyTemplateId.value))
    applyResult.value = result
    toast.push({ type: 'success', text: t('zone.templateApplied', { added: result.added || 0, skipped: result.skipped || 0 }) })
    await fetchZone()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('zone.templateApplyError') })
  } finally {
    applyLoading.value = false
  }
}

function openComments(rec) {
  commentsRecord.value = rec
  showCommentsModal.value = true
}

function openBulkImport() {
  bulkActionMode.value = 'import'
  bulkActionType.value = ''
  bulkSelectedRecords.value = []
  showBulkModal.value = true
}

function openBulkActions(payload) {
  if (payload.type === 'delete') {
    bulkDeleteRecords.value = payload.records || []
    showBulkDeleteDialog.value = true
    return
  }
  bulkActionMode.value = 'bulk_actions'
  bulkActionType.value = payload.type || ''
  bulkSelectedRecords.value = payload.records
  showBulkModal.value = true
}

async function handleBulkDelete() {
  if (!bulkDeleteRecords.value.length) return
  bulkDeleting.value = true
  try {
    const records = bulkDeleteRecords.value.map((r) => ({
      name: r.name,
      type: r.type,
      content: r.content
    }))
    const result = await recordsApi.bulk(zoneId.value, { action: 'delete', records })
    if (result.errors?.length) {
      toast.push({
        type: 'warning',
        text: t('bulk.appliedErrors', { applied: result.applied || 0, n: result.errors.length })
      })
    } else {
      toast.push({
        type: 'success',
        text: t('bulk.deletedCount', { n: result.applied || records.length })
      })
    }
    showBulkDeleteDialog.value = false
    bulkDeleteRecords.value = []
    await fetchZone()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('records.deleteError') })
  } finally {
    bulkDeleting.value = false
  }
}
</script>

<template>
  <AppLayout>
    <div v-if="loading" class="space-y-4">
      <div class="h-8 w-48 animate-pulse rounded bg-gray-200 dark:bg-gray-700" />
      <div class="h-4 w-32 animate-pulse rounded bg-gray-200 dark:bg-gray-700" />
    </div>

    <div v-else-if="zone" class="space-y-6">
      <!-- Header -->
      <div class="flex items-start justify-between">
        <div>
          <button
            class="mb-2 text-sm text-blue-600 hover:underline dark:text-blue-400"
            @click="router.push('/')"
          >
            {{ t('misc2.m_larr_open_in_the_list') }}
          </button>
          <h1 class="text-2xl font-bold">{{ zone.name }}</h1>
          <div class="mt-2 flex flex-wrap items-center gap-2">
            <span class="rounded-full bg-blue-100 px-2 py-0.5 text-xs font-medium text-blue-800 dark:bg-blue-900/30 dark:text-blue-400">
              {{ zone.kind }}
            </span>
            <span class="text-sm text-gray-500 dark:text-gray-400">Serial: {{ zone.serial }}</span>
            <span
              v-if="zone.dnssec"
              class="rounded-full bg-purple-100 px-2 py-0.5 text-xs font-medium text-purple-800 dark:bg-purple-900/30 dark:text-purple-400"
            >
              DNSSEC
            </span>
          </div>
        </div>

        <div class="flex flex-wrap gap-2">
          <button
            v-if="!isSlave && caps.enabled('zone_export')"
            class="rounded-lg border border-gray-300 px-3 py-2 text-sm hover:bg-gray-100 dark:border-gray-600 dark:hover:bg-gray-700"
            @click="handleExport"
          >
            {{ t('zone.export') }}
          </button>
          <button
            v-if="isMasterOrNative && caps.enabled('statistics')"
            class="rounded-lg border border-gray-300 px-3 py-2 text-sm hover:bg-gray-100 dark:border-gray-600 dark:hover:bg-gray-700"
            @click="handleNotify"
          >
            Notify
          </button>
          <button
            v-if="caps.enabled('statistics')"
            class="rounded-lg border border-gray-300 px-3 py-2 text-sm hover:bg-gray-100 dark:border-gray-600 dark:hover:bg-gray-700"
            @click="openRetrieve"
          >
            Retrieve AXFR
          </button>
          <button
            class="rounded-lg border border-gray-300 px-3 py-2 text-sm hover:bg-gray-100 dark:border-gray-600 dark:hover:bg-gray-700"
            @click="handleRectify"
          >
            Rectify
          </button>
          <button
            v-if="auth.isAdmin"
            class="rounded-lg border border-gray-300 px-3 py-2 text-sm hover:bg-gray-100 dark:border-gray-600 dark:hover:bg-gray-700"
            @click="openApplyTemplate"
          >
            {{ t('zones.applyTemplate') }}
          </button>
          <button
            v-if="!isSlave"
            class="rounded-lg border border-gray-300 px-3 py-2 text-sm hover:bg-gray-100 dark:border-gray-600 dark:hover:bg-gray-700"
            @click="openBulkImport"
          >
            {{ t('zones.bulkImport') }}
          </button>
          <button
            class="rounded-lg border border-gray-300 px-3 py-2 text-sm hover:bg-gray-100 dark:border-gray-600 dark:hover:bg-gray-700"
            @click="openSettings"
          >
            {{ t('zones.settings') }}
          </button>
          <button
            v-if="!isSlave"
            class="rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700"
            @click="openAddRecord"
          >
            {{ t('zones.addRecord') }}
          </button>
        </div>
      </div>

      <!-- Tabs -->
      <div class="flex gap-1 rounded-lg border border-gray-200 p-1 dark:border-gray-700">
        <button
          :class="[
            'rounded px-4 py-2 text-sm font-medium',
            activeTab === 'records' ? 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-600 hover:bg-gray-100 dark:text-gray-400 dark:hover:bg-gray-700'
          ]"
          @click="activeTab = 'records'"
        >
          {{ t('audit.record') }}
        </button>
        <button
          v-if="caps.enabled('metadata')"
          :class="[
            'rounded px-4 py-2 text-sm font-medium',
            activeTab === 'metadata' ? 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-600 hover:bg-gray-100 dark:text-gray-400 dark:hover:bg-gray-700'
          ]"
          @click="activeTab = 'metadata'"
        >
          Metadata
        </button>
        <button
          v-if="caps.enabled('dnssec')"
          :class="[
            'rounded px-4 py-2 text-sm font-medium',
            activeTab === 'dnssec' ? 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-600 hover:bg-gray-100 dark:text-gray-400 dark:hover:bg-gray-700'
          ]"
          @click="activeTab = 'dnssec'"
        >
          DNSSEC
        </button>
        <button
          :class="[
            'rounded px-4 py-2 text-sm font-medium',
            activeTab === 'settings' ? 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-600 hover:bg-gray-100 dark:text-gray-400 dark:hover:bg-gray-700'
          ]"
          @click="activeTab = 'settings'"
        >
          {{ t('zones.settings') }}
        </button>
      </div>

      <!-- Tab: Records -->
      <div v-if="activeTab === 'records'" class="rounded-lg border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-800">
        <RecordTable
          :records="records"
          :zone-name="zone.name"
          :is-slave="isSlave"
          :loading="false"
          :comments="comments"
          @edit="openEditRecord"
          @open-comments="openComments"
          @bulk-action="openBulkActions"
        />
      </div>

      <!-- Tab: Metadata -->
      <div v-if="activeTab === 'metadata'" class="rounded-lg border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-800">
        <MetadataEditor :zone-id="zoneId" @updated="fetchZone" />
      </div>

      <!-- Tab: DNSSEC -->
      <div v-if="activeTab === 'dnssec'" class="rounded-lg border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-800">
        <DnssecPanel :zone-id="zoneId" :zone="zone" @updated="fetchZone" />
      </div>

      <!-- Tab: Settings (inline) -->
      <div v-if="activeTab === 'settings'" class="rounded-lg border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-800">
        <h3 class="mb-4 font-semibold">{{ t('zones.zoneSettings') }}</h3>
        <div class="space-y-4">
          <div>
            <label class="mb-1 block text-sm font-medium">{{ t('zones.kind') }}</label>
            <select
              v-model="settingsKind"
              class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
            >
              <option value="Native">Native</option>
              <option value="Master">Master</option>
              <option value="Slave">Slave</option>
            </select>
          </div>
          <div v-if="settingsKind === 'Slave'">
            <label class="mb-1 block text-sm font-medium">{{ t('zones.mastersHint') }}</label>
            <input
              v-model="settingsMasters"
              type="text"
              placeholder="192.168.1.1, 10.0.0.1"
              class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
            />
          </div>
          <div>
            <label class="mb-1 block text-sm font-medium">Account</label>
            <input
              v-model="settingsAccount"
              type="text"
              placeholder="optional"
              class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
            />
          </div>
          <div>
            <button
              :disabled="savingSettings"
              class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
              @click="saveSettings"
            >
              {{ savingSettings ? t('common.saving') : t('common.save') }}
            </button>
          </div>
        </div>
      </div>
    </div>

    <RecordFormModal
      :show="showRecordModal"
      :record="editingRecord"
      :zone-name="zone?.name || ''"
      :existing-records="records"
      :edit-mode="editMode"
      @close="showRecordModal = false"
      @submit="handleRecordSubmit"
    />

    <!-- Retrieve AXFR Dialog -->
    <ConfirmDialog
      :show="showRetrieveDialog"
      title="Retrieve AXFR"
      :message="t('zone.retrieveDesc')"
      :confirm-text="t('zone.retrieveExec')"
      :loading="retrieving"
      @confirm="handleRetrieve"
      @cancel="showRetrieveDialog = false"
    >
      <div class="mb-4">
        <input
          v-model="retrievePrimary"
          type="text"
          :placeholder="t('misc2.m_primary_example_org_optional')"
          class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
        />
      </div>
    </ConfirmDialog>

    <!-- Apply Template Modal -->
    <Modal :show="showApplyTemplate" :title="t('zones.applyTemplate')" @close="showApplyTemplate = false">
      <div class="space-y-4">
        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('zone.template') }}</label>
          <select
            v-model="applyTemplateId"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          >
            <option value="" disabled>{{ t('zone.selectTemplate') }}</option>
            <option v-for="t in applyTemplateList" :key="t.id" :value="t.id">{{ t.name }}</option>
          </select>
        </div>
        <div v-if="applyResult" class="rounded-lg bg-green-50 p-3 text-sm text-green-700 dark:bg-green-900/30 dark:text-green-400">
          {{ t('misc.template_records', { added: applyResult.added || 0, skipped: applyResult.skipped || 0 }) }}<br>
        </div>
        <div class="flex justify-end gap-2">
          <button
            class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700"
            @click="showApplyTemplate = false"
          >
            {{ t('common.close') }}
          </button>
          <button
            :disabled="!applyTemplateId || applyLoading"
            class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
            @click="handleApplyTemplate"
          >
            {{ applyLoading ? t('bulk.applying') : t('bulk.apply') }}
          </button>
        </div>
      </div>
    </Modal>

    <!-- Settings Modal (kept for backward compat when not on settings tab) -->
    <Teleport to="body">
      <div
        v-if="showSettingsModal"
        class="fixed inset-0 z-50 flex items-center justify-center p-4"
        @click.self="showSettingsModal = false"
      >
        <div class="fixed inset-0 bg-black/50" @click="showSettingsModal = false" />
        <div class="relative z-10 w-full max-w-lg rounded-lg bg-white p-6 shadow-xl dark:bg-gray-800">
          <h3 class="mb-4 text-lg font-semibold">{{ t('zones.zoneSettings') }}</h3>
          <div class="space-y-4">
            <div>
              <label class="mb-1 block text-sm font-medium">{{ t('zones.kind') }}</label>
              <select
                v-model="settingsKind"
                class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
              >
                <option value="Native">Native</option>
                <option value="Master">Master</option>
                <option value="Slave">Slave</option>
              </select>
            </div>
            <div v-if="settingsKind === 'Slave'">
              <label class="mb-1 block text-sm font-medium">{{ t('zones.mastersHint') }}</label>
              <input
                v-model="settingsMasters"
                type="text"
                placeholder="192.168.1.1, 10.0.0.1"
                class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
              />
            </div>
            <div>
              <label class="mb-1 block text-sm font-medium">Account</label>
              <input
                v-model="settingsAccount"
                type="text"
                placeholder="optional"
                class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
              />
            </div>
          </div>
          <div class="mt-6 flex justify-end gap-2">
            <button
              class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700"
              @click="showSettingsModal = false"
            >
              {{ t('common.cancel') }}
            </button>
            <button
              :disabled="savingSettings"
              class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
              @click="saveSettings"
            >
              {{ savingSettings ? t('common.saving') : t('common.save') }}
            </button>
          </div>
        </div>
      </div>
    </Teleport>

    <CommentsModal
      :show="showCommentsModal"
      :zone-id="zoneId"
      :name="commentsRecord?.name || ''"
      :type="commentsRecord?.type || ''"
      :comments="commentsRecord ? comments.filter(c => c.name === commentsRecord.name && c.type === commentsRecord.type) : []"
      @close="showCommentsModal = false"
      @updated="fetchZone"
    />

    <ConfirmDialog
      :show="showBulkDeleteDialog"
      :title="t('bulk.deleteSelected')"
      :message="t('bulk.confirmDelete', { n: bulkDeleteRecords.length })"
      :confirm-text="t('common.delete')"
      :loading="bulkDeleting"
      @confirm="handleBulkDelete"
      @cancel="showBulkDeleteDialog = false"
    />

    <BulkRecordsModal
      :show="showBulkModal"
      :zone-id="zoneId"
      :zone-name="zone?.name || ''"
      :selected-records="bulkSelectedRecords"
      :action="bulkActionMode"
      :initial-action="bulkActionType"
      @close="showBulkModal = false"
      @applied="fetchZone"
    />
  </AppLayout>
</template>
