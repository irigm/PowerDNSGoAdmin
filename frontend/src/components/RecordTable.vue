<script setup>
import { ref, computed, watch } from 'vue'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const props = defineProps({
  records: { type: Array, default: () => [] },
  zoneName: { type: String, default: '' },
  isSlave: { type: Boolean, default: false },
  loading: { type: Boolean, default: false },
  comments: { type: Array, default: () => [] }
})

const emit = defineEmits(['edit', 'open-comments', 'bulk-action', 'bulk-import'])

const sortBy = ref('name')
const sortDir = ref('asc')
const search = ref('')
const filter = ref('all')
const selected = ref(new Set())

function relName(name) {
  if (name === props.zoneName) return '@'
  const suffix = '.' + props.zoneName
  if (name.endsWith(suffix)) {
    return name.slice(0, -suffix.length)
  }
  return name
}

function sortRecords(col) {
  if (sortBy.value === col) {
    sortDir.value = sortDir.value === 'asc' ? 'desc' : 'asc'
  } else {
    sortBy.value = col
    sortDir.value = 'asc'
  }
}

function isApex(name) {
  return name === props.zoneName
}

const filteredRecords = computed(() => {
  let list = [...props.records]

  if (filter.value === 'apex') {
    list = list.filter(
      (r) => isApex(r.name) && (r.type === 'SOA' || r.type === 'NS')
    )
  } else if (filter.value === 'other') {
    list = list.filter(
      (r) => !isApex(r.name) || (r.type !== 'SOA' && r.type !== 'NS')
    )
  }

  if (search.value) {
    const q = search.value.toLowerCase()
    list = list.filter(
      (r) =>
        relName(r.name).toLowerCase().includes(q) ||
        r.type.toLowerCase().includes(q) ||
        r.content.toLowerCase().includes(q)
    )
  }

  list.sort((a, b) => {
    let va = a[sortBy.value] || ''
    let vb = b[sortBy.value] || ''
    if (sortBy.value === 'name') {
      va = relName(va)
      vb = relName(vb)
    }
    if (typeof va === 'string') {
      va = va.toLowerCase()
      vb = vb.toLowerCase()
    }
    if (va < vb) return sortDir.value === 'asc' ? -1 : 1
    if (va > vb) return sortDir.value === 'asc' ? 1 : -1
    return 0
  })

  return list
})

function commentCount(rec) {
  if (!props.comments) return 0
  return props.comments.filter((c) => c.name === rec.name && c.type === rec.type).length
}

function hostUrl(host, scheme) {
  const clean = String(host || '').trim().replace(/\.$/, '')
  if (!clean || clean.includes('*') || /\s/.test(clean)) return ''
  if (!/^[a-zA-Z0-9._:-]+$/.test(clean)) return ''
  const target = clean.includes(':') ? `[${clean}]` : clean
  return `${scheme}://${target}`
}

function recordNameUrl(rec) {
  if (!['A', 'AAAA', 'CNAME'].includes(rec.type)) return ''
  return hostUrl(rec.name, 'http')
}

function recordValueUrl(rec) {
  if (!['A', 'AAAA', 'CNAME'].includes(rec.type)) return ''
  return hostUrl(rec.content, 'http')
}

function isSelectable(rec) {
  if (isApex(rec.name) && rec.type === 'NS') return false
  return true
}

function selectionKey(rec) {
  return `${rec.name}|${rec.type}|${rec.content}`
}

const allSelectableSelected = computed(() => {
  const selectable = filteredRecords.value.filter(isSelectable)
  return selectable.length > 0 && selectable.every((r) => selected.value.has(selectionKey(r)))
})

function toggleSelectAll() {
  if (allSelectableSelected.value) {
    const keys = filteredRecords.value.filter(isSelectable).map(selectionKey)
    const next = new Set(selected.value)
    keys.forEach((k) => next.delete(k))
    selected.value = next
  } else {
    const next = new Set(selected.value)
    filteredRecords.value.filter(isSelectable).forEach((r) => next.add(selectionKey(r)))
    selected.value = next
  }
}

function toggleSelect(rec) {
  const key = selectionKey(rec)
  const next = new Set(selected.value)
  if (next.has(key)) {
    next.delete(key)
  } else {
    next.add(key)
  }
  selected.value = next
}

const selectedRecords = computed(() => {
  return props.records.filter((r) => selected.value.has(selectionKey(r)))
})

watch(
  () => props.records,
  (records) => {
    if (selected.value.size === 0) return
    const existing = new Set(records.map(selectionKey))
    const next = new Set([...selected.value].filter((key) => existing.has(key)))
    if (next.size !== selected.value.size) selected.value = next
  }
)

const selectionCount = computed(() => selected.value.size)

function clearSelection() {
  selected.value = new Set()
}

function openBulkDelete() {
  emit('bulk-action', { type: 'delete', records: selectedRecords.value })
}

function openBulkTtl() {
  emit('bulk-action', { type: 'set_ttl', records: selectedRecords.value })
}

function openBulkDisabled() {
  emit('bulk-action', { type: 'set_disabled', records: selectedRecords.value })
}
</script>

<template>
  <div>
    <div class="mb-4 flex flex-wrap items-center gap-3">
      <div class="flex gap-1 rounded-lg border border-gray-200 p-1 dark:border-gray-700">
        <button
          :class="[
            'rounded px-3 py-1 text-sm',
            filter === 'all' ? 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-600 hover:bg-gray-100 dark:text-gray-400 dark:hover:bg-gray-700'
          ]"
          @click="filter = 'all'"
        >
          {{ t('records.all') }}
        </button>
        <button
          :class="[
            'rounded px-3 py-1 text-sm',
            filter === 'apex' ? 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-600 hover:bg-gray-100 dark:text-gray-400 dark:hover:bg-gray-700'
          ]"
          @click="filter = 'apex'"
        >
          SOA/NS (apex)
        </button>
        <button
          :class="[
            'rounded px-3 py-1 text-sm',
            filter === 'other' ? 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-600 hover:bg-gray-100 dark:text-gray-400 dark:hover:bg-gray-700'
          ]"
          @click="filter = 'other'"
        >
          {{ t('records.other') }}
        </button>
      </div>

      <div class="relative flex-1 min-w-[200px]">
        <input
          v-model="search"
          type="text"
          :placeholder="t('records.searchPlaceholder')"
          class="w-full rounded-lg border border-gray-300 bg-white py-2 pl-10 pr-4 text-sm focus:border-blue-500 focus:outline-none dark:border-gray-600 dark:bg-gray-800 dark:text-gray-100"
        />
        <svg
          class="absolute left-3 top-2.5 h-4 w-4 text-gray-400"
          fill="none"
          viewBox="0 0 24 24"
          stroke="currentColor"
        >
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z" />
        </svg>
      </div>
    </div>

    <div v-if="!isSlave && selectionCount > 0" class="mb-4 flex flex-wrap items-center gap-2 rounded-lg border border-blue-200 bg-blue-50 p-3 dark:border-blue-800 dark:bg-blue-900/20">
      <span class="text-sm font-medium text-blue-700 dark:text-blue-400">{{ t('misc.selected', { n: selectionCount }) }}</span>
      <button
        class="rounded bg-red-600 px-3 py-1 text-sm text-white hover:bg-red-700"
        @click="openBulkDelete"
      >
        {{ t('bulk.deleteSelected') }}
      </button>
      <button
        class="rounded border border-gray-300 px-3 py-1 text-sm hover:bg-gray-100 dark:border-gray-600 dark:hover:bg-gray-700"
        @click="openBulkTtl"
      >
        {{ t('bulk.changeTtl') }}
      </button>
      <button
        class="rounded border border-gray-300 px-3 py-1 text-sm hover:bg-gray-100 dark:border-gray-600 dark:hover:bg-gray-700"
        @click="openBulkDisabled"
      >
        {{ t('records.enableDisable') }}
      </button>
      <button
        class="rounded border border-gray-300 px-3 py-1 text-sm hover:bg-gray-100 dark:border-gray-600 dark:hover:bg-gray-700"
        @click="clearSelection"
      >
        {{ t('records.clearSelection') }}
      </button>
    </div>

    <div v-if="isSlave" class="mb-4 rounded-lg bg-orange-50 p-3 text-sm text-orange-700 dark:bg-orange-900/30 dark:text-orange-400">
      {{ t('records.slaveNotice') }}
    </div>

    <div class="overflow-x-auto">
      <table class="w-full text-left text-sm">
        <thead>
          <tr class="border-b border-gray-200 dark:border-gray-700">
            <th v-if="!isSlave" class="w-10 px-4 py-3">
              <input
                type="checkbox"
                :checked="allSelectableSelected"
                class="h-4 w-4 rounded"
                @change="toggleSelectAll"
              />
            </th>
            <th
              class="cursor-pointer px-4 py-3 font-medium hover:bg-gray-50 dark:hover:bg-gray-800"
              @click="sortRecords('name')"
            >
              {{ t('tokens.name') }}
              <span v-if="sortBy === 'name'">{{ sortDir === 'asc' ? '▲' : '▼' }}</span>
            </th>
            <th
              class="cursor-pointer px-4 py-3 font-medium hover:bg-gray-50 dark:hover:bg-gray-800"
              @click="sortRecords('type')"
            >
              {{ t('zones.kind') }}
              <span v-if="sortBy === 'type'">{{ sortDir === 'asc' ? '▲' : '▼' }}</span>
            </th>
            <th class="px-4 py-3 font-medium">TTL</th>
            <th class="px-4 py-3 font-medium">{{ t('monitor.value') }}</th>
            <th class="px-4 py-3 font-medium">{{ t('common.status') }}</th>
            <th class="px-4 py-3 font-medium">{{ t('records.comments') }}</th>
            <th v-if="!isSlave" class="px-4 py-3 font-medium">{{ t('common.actions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="loading">
            <td :colspan="isSlave ? 7 : 8" class="px-4 py-8 text-center text-gray-500">{{ t('common.loading') }}</td>
          </tr>
          <tr v-else-if="filteredRecords.length === 0">
            <td :colspan="isSlave ? 7 : 8" class="px-4 py-8 text-center text-gray-500">{{ t('records.noRecords') }}</td>
          </tr>
          <tr
            v-for="(rec, idx) in filteredRecords"
            :key="idx"
            class="border-b border-gray-100 dark:border-gray-800"
          >
            <td v-if="!isSlave" class="px-4 py-2">
              <input
                v-if="isSelectable(rec)"
                type="checkbox"
                :checked="selected.has(selectionKey(rec))"
                class="h-4 w-4 rounded"
                @change="toggleSelect(rec)"
              />
              <span v-else class="inline-block h-4 w-4" />
            </td>
            <td class="px-4 py-2 font-mono text-sm">
              <a
                v-if="recordNameUrl(rec)"
                :href="recordNameUrl(rec)"
                target="_blank"
                rel="noopener noreferrer"
                class="text-blue-600 hover:underline dark:text-blue-400"
                :title="recordNameUrl(rec)"
              >
                {{ relName(rec.name) }}
              </a>
              <span v-else>{{ relName(rec.name) }}</span>
            </td>
            <td class="px-4 py-2">
              <span class="rounded bg-gray-100 px-2 py-0.5 text-xs font-medium dark:bg-gray-700">{{ rec.type }}</span>
            </td>
            <td class="px-4 py-2">{{ rec.ttl }}</td>
            <td class="max-w-xs truncate px-4 py-2 font-mono text-sm">
              <a
                v-if="recordValueUrl(rec)"
                :href="recordValueUrl(rec)"
                target="_blank"
                rel="noopener noreferrer"
                class="text-blue-600 hover:underline dark:text-blue-400"
                :title="recordValueUrl(rec)"
              >
                {{ rec.content }}
              </a>
              <span v-else>{{ rec.content }}</span>
            </td>
            <td class="px-4 py-2">
              <span
                v-if="rec.disabled"
                class="rounded bg-yellow-100 px-2 py-0.5 text-xs text-yellow-800 dark:bg-yellow-900/30 dark:text-yellow-400"
              >
                {{ t('records.disabled') }}
              </span>
            </td>
            <td class="px-4 py-2">
              <button
                v-if="commentCount(rec) > 0"
                class="inline-flex items-center gap-1 rounded bg-blue-100 px-2 py-0.5 text-xs font-medium text-blue-700 hover:bg-blue-200 dark:bg-blue-900/30 dark:text-blue-400 dark:hover:bg-blue-900/50"
                @click="$emit('open-comments', rec)"
              >
                <svg class="h-3 w-3" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M7 8h10M7 12h4m1 8l-4-4H5a2 2 0 01-2-2V6a2 2 0 012-2h14a2 2 0 012 2v8a2 2 0 01-2 2h-3l-4 4z" /></svg>
                {{ commentCount(rec) }}
              </button>
              <button
                v-else-if="!isSlave"
                class="text-xs text-gray-400 hover:text-blue-600 dark:hover:text-blue-400"
                :title="t('records.addComment')"
                @click="$emit('open-comments', rec)"
              >
                <svg class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M7 8h10M7 12h4m1 8l-4-4H5a2 2 0 01-2-2V6a2 2 0 012-2h14a2 2 0 012 2v8a2 2 0 01-2 2h-3l-4 4z" /></svg>
              </button>
            </td>
            <td v-if="!isSlave" class="px-4 py-2">
              <div class="flex gap-1">
                <button
                  v-if="!(isApex(rec.name) && rec.type === 'NS')"
                  class="rounded px-2 py-1 text-sm text-blue-600 hover:bg-blue-50 dark:text-blue-400 dark:hover:bg-blue-900/30"
                  :title="isApex(rec.name) && rec.type === 'SOA' ? t('misc.edit_soa') : ''"
                  @click="$emit('edit', rec)"
                >
                  {{ t('common.edit') }}
                </button>
                <span
                  v-if="isApex(rec.name) && rec.type === 'NS'"
                  class="cursor-not-allowed text-xs text-gray-400"
                  :title="t('misc.apex_ns_records_cannot_be_delete')"
                >
                  {{ t('records.readOnly') }}
                </span>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>
