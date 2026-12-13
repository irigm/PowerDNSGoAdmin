<script setup>
import { ref, computed, watch } from 'vue'
import { recordsApi } from '../api/index.js'
import { useToastStore } from '../stores/toast.js'
import Modal from './Modal.vue'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const props = defineProps({
  show: { type: Boolean, default: false },
  zoneId: { type: String, default: '' },
  zoneName: { type: String, default: '' },
  selectedRecords: { type: Array, default: () => [] },
  action: { type: String, default: 'import' },
  initialAction: { type: String, default: '' }
})

const emit = defineEmits(['close', 'applied'])

const toast = useToastStore()

const activeTab = ref('text')
const textContent = ref('')
const bulkAction = ref('set_ttl')
const bulkTtl = ref(3600)
const bulkDisabled = ref(false)

const processing = ref(false)
const planResult = ref(null)
const errors = ref([])
const parseErrors = ref([])

const PARSE_ERROR_COLOR = 'text-red-600 dark:text-red-400'

watch(
  () => props.show,
  (open) => {
    if (!open) return
    planResult.value = null
    errors.value = []
    if (props.action === 'bulk_actions') {
      activeTab.value = props.selectedRecords.length > 0 ? 'actions' : 'text'
      if (props.initialAction) bulkAction.value = props.initialAction
    } else {
      activeTab.value = 'text'
    }
  }
)

function parseLine(line, idx) {
  const trimmed = line.trim()
  if (!trimmed || trimmed.startsWith(';') || trimmed.startsWith('#')) return null
  const parts = trimmed.split(/\s+/)
  if (parts.length < 3) {
    return { line: idx + 1, error: t('misc.not_enough_fields_minimum_name_t') }
  }
  let name, ttl, type, content
  if (parts.length === 3) {
    [name, type, content] = parts
  } else if (parts.length >= 4) {
    const secondIsNumber = /^\d+$/.test(parts[1])
    if (secondIsNumber) {
      [name, ttl, type, ...content] = parts
      ttl = Number(ttl)
    } else {
      [name, type, ...content] = parts
    }
  }
  if (!name || !type || (!content || content.length === 0)) {
    return { line: idx + 1, error: t('misc.empty_name_type_or_value') }
  }
  const result = { name: name.replace(/\.$/, ''), type: type.toUpperCase(), content: Array.isArray(content) ? content.join(' ') : content }
  if (ttl !== undefined && ttl !== null) result.ttl = Number(ttl)
  return result
}

const parsedRecords = computed(() => {
  const lines = textContent.value.split('\n')
  const result = []
  const errs = []
  lines.forEach((line, idx) => {
    const parsed = parseLine(line, idx)
    if (parsed === null) return
    if (parsed.error) {
      errs.push(parsed)
    } else {
      result.push(parsed)
    }
  })
  parseErrors.value = errs
  return result
})

const hasValidRecords = computed(() => parsedRecords.value.length > 0)
const hasParseErrors = computed(() => parseErrors.value.length > 0)

function getBulkPayload(dryRun) {
  if (props.action === 'import' || activeTab.value === 'text') {
    const records = parsedRecords.value.map((r) => ({
      name: r.name,
      type: r.type,
      content: r.content,
      ...(r.ttl ? { ttl: r.ttl } : {})
    }))
    return { action: 'create', records, dry_run: dryRun }
  }
  if (activeTab.value === 'actions') {
    const base = props.selectedRecords.map((r) => ({
      name: r.name,
      type: r.type
    }))
    if (bulkAction.value === 'set_ttl') {
      return { action: 'set_ttl', records: base, ttl: bulkTtl.value, dry_run: dryRun }
    }
    if (bulkAction.value === 'set_disabled') {
      return { action: 'set_disabled', records: base, disabled: bulkDisabled.value, dry_run: dryRun }
    }
    if (bulkAction.value === 'delete') {
      const records = props.selectedRecords.map((r) => ({
        name: r.name,
        type: r.type,
        content: r.content
      }))
      return { action: 'delete', records, dry_run: dryRun }
    }
  }
  return null
}

async function handleCheck() {
  const payload = getBulkPayload(true)
  if (!payload || payload.records.length === 0) {
    toast.push({ type: 'error', text: t('bulk.noRecordsToCheck') })
    return
  }
  processing.value = true
  planResult.value = null
  errors.value = []
  try {
    const result = await recordsApi.bulk(props.zoneId, payload)
    planResult.value = result
    errors.value = result.errors || []
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('bulk.checkError') })
  } finally {
    processing.value = false
  }
}

async function handleApply() {
  const payload = getBulkPayload(false)
  if (!payload || payload.records.length === 0) {
    toast.push({ type: 'error', text: t('bulk.noRecordsToApply') })
    return
  }
  processing.value = true
  planResult.value = null
  errors.value = []
  try {
    const result = await recordsApi.bulk(props.zoneId, payload)
    planResult.value = result
    errors.value = result.errors || []
    if (errors.value.length === 0) {
      toast.push({ type: 'success', text: t('bulk.appliedSkipped', { applied: result.applied, skipped: result.skipped }) })
      emit('applied')
      emit('close')
    } else {
      toast.push({ type: 'warning', text: t('bulk.appliedErrors', { applied: result.applied, n: errors.value.length }) })
    }
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('bulk.applyError') })
  } finally {
    processing.value = false
  }
}
</script>

<template>
  <Modal :show="show" :title="t('bulk.title')" max-width="max-w-2xl" @close="$emit('close')">
    <div class="space-y-4">
      <div v-if="action === 'bulk_actions'" class="flex gap-1 rounded-lg border border-gray-200 p-1 dark:border-gray-700">
        <button
          v-if="selectedRecords.length > 0"
          :class="[
            'rounded px-3 py-1 text-sm',
            activeTab === 'actions'
              ? 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400'
              : 'text-gray-600 hover:bg-gray-100 dark:text-gray-400 dark:hover:bg-gray-700'
          ]"
          @click="activeTab = 'actions'"
        >
          {{ t('bulk.actionsCount', { n: selectedRecords.length }) }}
        </button>
        <button
          :class="[
            'rounded px-3 py-1 text-sm',
            activeTab === 'text'
              ? 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400'
              : 'text-gray-600 hover:bg-gray-100 dark:text-gray-400 dark:hover:bg-gray-700'
          ]"
          @click="activeTab = 'text'"
        >
          {{ t('bulk.textTab') }}
        </button>
      </div>

      <template v-if="activeTab === 'text'">
        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('bulk.recordsHint') }}</label>
          <div class="mb-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('bulk.recordsFormat') }}
          </div>
          <textarea
            v-model="textContent"
            rows="8"
            placeholder="www 3600 IN A 1.2.3.4&#10;mail IN MX 10 mail.example.org"
            class="w-full rounded border border-gray-300 px-3 py-2 font-mono text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
        </div>
        <div v-if="hasValidRecords" class="text-sm text-gray-600 dark:text-gray-400">
          {{ t('bulk.parsedCount', { n: parsedRecords.length }) }}
        </div>
        <div v-if="hasParseErrors" class="space-y-1">
          <div
            v-for="pe in parseErrors"
            :key="pe.line"
            :class="['text-sm', PARSE_ERROR_COLOR]"
          >
            {{ t('bulk.lineError', { line: pe.line, error: pe.error }) }}
          </div>
        </div>
      </template>

      <template v-if="activeTab === 'actions' && action === 'bulk_actions'">
        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('bulk.action') }}</label>
          <select
            v-model="bulkAction"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          >
            <option value="set_ttl">{{ t('bulk.changeTtl') }}</option>
            <option value="set_disabled">{{ t('bulk.enableDisable') }}</option>
          </select>
        </div>
        <div v-if="bulkAction === 'set_ttl'">
          <label class="mb-1 block text-sm font-medium">{{ t('bulk.newTtl') }}</label>
          <input
            v-model.number="bulkTtl"
            type="number"
            min="0"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
        </div>
        <div v-if="bulkAction === 'set_disabled'">
          <label class="flex items-center gap-2 text-sm font-medium">
            <input v-model="bulkDisabled" type="checkbox" class="h-4 w-4 rounded" />
            {{ t('bulk.disableRecords') }}
          </label>
        </div>
        <div class="text-sm text-gray-600 dark:text-gray-400">
          {{ t('bulk.selectedCount', { n: selectedRecords.length }) }}
        </div>
      </template>

      <div class="flex justify-end gap-2">
        <button
          :disabled="processing"
          class="rounded border border-gray-300 px-4 py-2 text-sm hover:bg-gray-100 disabled:opacity-50 dark:border-gray-600 dark:hover:bg-gray-700"
          @click="handleCheck"
        >
          {{ processing ? t('bulk.checking') : t('bulk.check') }}
        </button>
        <button
          :disabled="processing || (activeTab === 'text' && (!hasValidRecords || hasParseErrors))"
          class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
          @click="handleApply"
        >
          {{ processing ? t('bulk.applying') : t('bulk.apply') }}
        </button>
      </div>

      <div v-if="planResult" class="rounded border border-gray-200 p-4 dark:border-gray-600">
        <h4 class="mb-2 text-sm font-semibold">{{ t('bulk.result') }}</h4>
        <div class="mb-2 flex gap-4 text-sm">
          <span>{{ t('misc.applied') }} <strong>{{ planResult.applied }}</strong></span>
          <span>{{ t('misc.skipped') }} <strong>{{ planResult.skipped }}</strong></span>
        </div>
        <div v-if="planResult.planned && planResult.planned.length" class="mb-2">
          <div class="mb-1 text-xs font-medium text-gray-500">{{ t('bulk.plan') }}</div>
          <div class="max-h-40 overflow-auto rounded bg-gray-50 p-2 dark:bg-gray-900/50">
            <div v-for="(p, i) in planResult.planned" :key="i" class="font-mono text-xs">
              {{ p.name }} {{ p.type }} {{ p.ttl }} {{ p.disabled ? 'disabled' : '' }} {{ p.content }}
            </div>
          </div>
        </div>
      </div>

      <div v-if="errors.length" class="rounded border border-red-200 p-4 dark:border-red-800">
        <h4 class="mb-2 text-sm font-semibold text-red-700 dark:text-red-400">{{ t('bulk.errorsCount', { n: errors.length }) }}</h4>
        <div class="max-h-40 overflow-auto space-y-1">
          <div
            v-for="err in errors"
            :key="err.index"
            class="text-sm text-red-600 dark:text-red-400"
          >
            {{ t('bulk.rowError', { index: err.index + 1, error: err.error }) }}
          </div>
        </div>
      </div>

      <div class="flex justify-end">
        <button
          class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700"
          @click="$emit('close')"
        >
          {{ t('common.close') }}
        </button>
      </div>
    </div>
  </Modal>
</template>
