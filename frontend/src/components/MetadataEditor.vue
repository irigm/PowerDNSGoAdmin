<script setup>
import { ref, onMounted, watch } from 'vue'
import { metadataApi } from '../api/index.js'
import { useToastStore } from '../stores/toast.js'
import ConfirmDialog from './ConfirmDialog.vue'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const props = defineProps({
  zoneId: { type: String, required: true }
})

const emit = defineEmits(['updated'])

const toast = useToastStore()
const metadata = ref([])
const loading = ref(true)

const knownKinds = [
  'ALLOW-AXFR-FROM',
  'AXFR-SOURCE',
  'SOA-EDIT',
  'SOA-EDIT-API',
  'ALLOW-DNSUPDATE-FROM',
  'NOTIFY-DNSUPDATE',
  'FORWARD-DNSUPDATE',
  'TSIG-ALLOW-AXFR',
  'PUBLISH-CDNSKEY',
  'PUBLISH-CDS'
]

const kindSuggestions = ref([])
const showAddForm = ref(false)
const newKind = ref('')
const newKindMode = ref('select')
const newValues = ref([''])

const showDeleteDialog = ref(false)
const deletingKind = ref('')
const deleting = ref(false)

const editingKind = ref(null)
const editValues = ref([])

async function fetchMetadata() {
  loading.value = true
  try {
    metadata.value = await metadataApi.list(props.zoneId)
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('metadata.loadError') })
  } finally {
    loading.value = false
  }
}

async function fetchKinds() {
  try {
    const data = await metadataApi.kinds(props.zoneId)
    kindSuggestions.value = (data.kinds || []).map((k) => k.kind)
  } catch {
    kindSuggestions.value = knownKinds
  }
}

onMounted(() => {
  fetchMetadata()
  fetchKinds()
})

watch(() => props.zoneId, () => {
  fetchMetadata()
})

function openAdd() {
  newKind.value = ''
  newKindMode.value = 'select'
  newValues.value = ['']
  showAddForm.value = true
}

function allKinds() {
  const existing = metadata.value.map((m) => m.kind)
  const suggestions = kindSuggestions.value.length ? kindSuggestions.value : knownKinds
  return suggestions.filter((k) => !existing.includes(k))
}

function addValue(arr) {
  arr.push('')
}

function removeValue(arr, i) {
  arr.splice(i, 1)
}

async function handleAdd() {
  const kind = newKindMode.value === 'select' ? newKind.value : newKind.value.trim()
  if (!kind) {
    toast.push({ type: 'error', text: t('metadata.specifyKind') })
    return
  }
  const values = newValues.value.filter((v) => v.trim())
  try {
    await metadataApi.put(props.zoneId, kind, values)
    toast.push({ type: 'success', text: t('metadata.saved') })
    showAddForm.value = false
    await fetchMetadata()
    emit('updated')
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('records.saveError') })
  }
}

function startEdit(m) {
  editingKind.value = m.kind
  editValues.value = [...(m.values || [])]
}

function cancelEdit() {
  editingKind.value = null
  editValues.value = []
}

async function saveEdit() {
  const values = editValues.value.filter((v) => v.trim())
  try {
    await metadataApi.put(props.zoneId, editingKind.value, values)
    toast.push({ type: 'success', text: t('metadata.updated') })
    editingKind.value = null
    editValues.value = []
    await fetchMetadata()
    emit('updated')
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('records.saveError') })
  }
}

function openDelete(kind) {
  deletingKind.value = kind
  showDeleteDialog.value = true
}

async function handleDelete() {
  deleting.value = true
  try {
    await metadataApi.remove(props.zoneId, deletingKind.value)
    toast.push({ type: 'success', text: t('metadata.deleted') })
    showDeleteDialog.value = false
    await fetchMetadata()
    emit('updated')
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('records.deleteError') })
  } finally {
    deleting.value = false
  }
}
</script>

<template>
  <div class="space-y-4">
    <div class="flex items-center justify-between">
      <h3 class="font-semibold">{{ t('metadata.title') }}</h3>
      <button
        class="rounded bg-blue-600 px-3 py-1.5 text-sm text-white hover:bg-blue-700"
        @click="openAdd"
      >
        {{ t('common.add') }}
      </button>
    </div>

    <div v-if="loading" class="text-sm text-gray-500">{{ t('common.loading') }}</div>

    <div v-else-if="metadata.length === 0 && !showAddForm" class="rounded-lg border border-dashed border-gray-300 p-6 text-center text-sm text-gray-500 dark:border-gray-600">
      {{ t('metadata.notSet') }}
    </div>

    <div v-else class="space-y-3">
      <div
        v-for="m in metadata"
        :key="m.kind"
        class="rounded-lg border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-800"
      >
        <template v-if="editingKind === m.kind">
          <div class="mb-2 font-medium">{{ m.kind }}</div>
          <div class="space-y-2">
            <div v-for="(v, i) in editValues" :key="i" class="flex gap-2">
              <input
                v-model="editValues[i]"
                type="text"
                class="flex-1 rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
              />
              <button
                type="button"
                class="rounded px-2 text-red-500 hover:bg-red-50 dark:hover:bg-red-900/30"
                @click="removeValue(editValues, i)"
              >
                &times;
              </button>
            </div>
          </div>
          <div class="mt-3 flex gap-2">
            <button class="text-sm text-blue-600 hover:underline" @click="addValue(editValues)">{{ t('misc.add') }}</button>
            <div class="flex-1" />
            <button
              class="rounded px-3 py-1 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700"
              @click="cancelEdit"
            >
              {{ t('common.cancel') }}
            </button>
            <button
              class="rounded bg-blue-600 px-3 py-1 text-sm text-white hover:bg-blue-700"
              @click="saveEdit"
            >
              {{ t('common.save') }}
            </button>
          </div>
        </template>

        <template v-else>
          <div class="flex items-start justify-between">
            <div>
              <div class="font-medium">{{ m.kind }}</div>
              <div class="mt-1 space-y-0.5">
                <div v-for="(v, i) in m.values" :key="i" class="font-mono text-sm text-gray-600 dark:text-gray-400">{{ v }}</div>
              </div>
            </div>
            <div class="flex gap-1">
              <button
                class="rounded px-2 py-1 text-sm text-blue-600 hover:bg-blue-50 dark:text-blue-400 dark:hover:bg-blue-900/30"
                @click="startEdit(m)"
              >
                {{ t('common.edit') }}
              </button>
              <button
                class="rounded px-2 py-1 text-sm text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-900/30"
                @click="openDelete(m.kind)"
              >
                {{ t('common.delete') }}
              </button>
            </div>
          </div>
        </template>
      </div>
    </div>

    <!-- Add Form -->
    <div v-if="showAddForm" class="rounded-lg border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-800">
      <h4 class="mb-3 font-medium">{{ t('metadata.addMetadata') }}</h4>
      <div class="mb-3">
        <div class="mb-2 flex gap-2 text-sm">
          <button
            :class="[
              'rounded px-3 py-1',
              newKindMode === 'select' ? 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-600 hover:bg-gray-100 dark:text-gray-400 dark:hover:bg-gray-700'
            ]"
            @click="newKindMode = 'select'"
          >
            {{ t('metadata.select') }}
          </button>
          <button
            :class="[
              'rounded px-3 py-1',
              newKindMode === 'custom' ? 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-600 hover:bg-gray-100 dark:text-gray-400 dark:hover:bg-gray-700'
            ]"
            @click="newKindMode = 'custom'"
          >
            {{ t('metadata.custom') }}
          </button>
        </div>
        <select
          v-if="newKindMode === 'select'"
          v-model="newKind"
          class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
        >
          <option value="" disabled>{{ t('metadata.selectKind') }}</option>
          <option v-for="k in allKinds()" :key="k" :value="k">{{ k }}</option>
        </select>
        <input
          v-else
          v-model="newKind"
          type="text"
          :placeholder="t('metadata.customKind')"
          class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
        />
      </div>
      <div class="mb-3 space-y-2">
        <label class="text-sm font-medium">{{ t('metadata.values') }}</label>
        <div v-for="(v, i) in newValues" :key="i" class="flex gap-2">
          <input
            v-model="newValues[i]"
            type="text"
            class="flex-1 rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
          <button
            v-if="newValues.length > 1"
            type="button"
            class="rounded px-2 text-red-500 hover:bg-red-50 dark:hover:bg-red-900/30"
            @click="removeValue(newValues, i)"
          >
            &times;
          </button>
        </div>
        <button class="text-sm text-blue-600 hover:underline" @click="addValue(newValues)">{{ t('metadata.addValue') }}</button>
      </div>
      <div class="flex justify-end gap-2">
        <button
          class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700"
          @click="showAddForm = false"
        >
          {{ t('common.cancel') }}
        </button>
        <button
          class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700"
          @click="handleAdd"
        >
          {{ t('common.save') }}
        </button>
      </div>
    </div>

    <ConfirmDialog
      :show="showDeleteDialog"
      :title="t('metadata.deleteConfirm')"
      :message="t('metadata.deleteMessage', { kind: deletingKind })"
      :confirm-text="t('common.delete')"
      :loading="deleting"
      @confirm="handleDelete"
      @cancel="showDeleteDialog = false"
    />
  </div>
</template>
