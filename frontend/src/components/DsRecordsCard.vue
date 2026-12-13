<script setup>
import { ref, computed } from 'vue'
import { useToastStore } from '../stores/toast.js'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const props = defineProps({
  ds: { type: Array, default: () => [] },
  cds: { type: Array, default: () => [] }
})

const toast = useToastStore()
const mode = ref('text')

const allRecords = computed(() => {
  const records = []
  for (const d of props.ds) {
    records.push({ type: 'DS', value: d })
  }
  for (const c of props.cds) {
    records.push({ type: 'CDS', value: c })
  }
  return records
})

const textOutput = computed(() => {
  return allRecords.value.map((r) => `${r.type}: ${r.value}`).join('\n')
})

const csvOutput = computed(() => {
  return allRecords.value.map((r) => `${r.type},${r.value}`).join('\n')
})

function copyAll() {
  navigator.clipboard.writeText(mode.value === 'csv' ? csvOutput.value : textOutput.value)
  toast.push({ type: 'success', text: t('common.copyToClipboard') })
}
</script>

<template>
  <div class="rounded-lg border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-800">
    <div class="mb-3 flex items-center justify-between">
      <h4 class="font-medium">{{ t('misc.ds_cds_records') }}</h4>
      <div class="flex gap-2">
        <button
          :class="[
            'rounded px-2 py-1 text-xs',
            mode === 'text' ? 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-500 hover:bg-gray-100 dark:hover:bg-gray-700'
          ]"
          @click="mode = 'text'"
        >
          {{ t('bulk.textTab') }}
        </button>
        <button
          :class="[
            'rounded px-2 py-1 text-xs',
            mode === 'csv' ? 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-500 hover:bg-gray-100 dark:hover:bg-gray-700'
          ]"
          @click="mode = 'csv'"
        >
          CSV
        </button>
        <button
          class="rounded bg-gray-200 px-2 py-1 text-xs hover:bg-gray-300 dark:bg-gray-600 dark:hover:bg-gray-500"
          @click="copyAll"
        >
          {{ t('totp.copyAll') }}
        </button>
      </div>
    </div>

    <div v-if="allRecords.length === 0" class="text-sm text-gray-500">
      {{ t('misc.no_ds_cds_records') }}
    </div>

    <div v-else>
      <pre class="overflow-auto rounded bg-gray-50 p-3 text-xs dark:bg-gray-900/50">{{ mode === 'csv' ? csvOutput : textOutput }}</pre>
    </div>
  </div>
</template>
