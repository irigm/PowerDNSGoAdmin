<script setup>
import { ref, computed, watch, onBeforeUnmount } from 'vue'
import { useRouter } from 'vue-router'
import { searchApi } from '../api/index.js'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const router = useRouter()
const query = ref('')
const results = ref(null)
const open = ref(false)
const loading = ref(false)
const highlightIndex = ref(-1)
const inputRef = ref(null)
let debounceTimer = null

const zoneResults = computed(() => {
  if (!results.value?.items) return []
  return results.value.items.filter((i) => i.object_type === 'zone')
})

const recordResults = computed(() => {
  if (!results.value?.items) return []
  return results.value.items.filter((i) => i.object_type === 'record')
})

const allItems = computed(() => {
  if (!results.value?.items) return []
  return results.value.items
})

watch(query, (val) => {
  clearTimeout(debounceTimer)
  highlightIndex.value = -1
  if (!val || val.trim().length < 2) {
    results.value = null
    open.value = false
    return
  }
  debounceTimer = setTimeout(async () => {
    loading.value = true
    try {
      results.value = await searchApi.query(val.trim(), 25)
      open.value = true
    } catch {
      results.value = null
    } finally {
      loading.value = false
    }
  }, 300)
})

function navigateTo(item) {
  open.value = false
  query.value = ''
  const zoneId = item.zone_id || item.zone
  if (item.object_type === 'record' && zoneId) {
    router.push(`/zones/${encodeURIComponent(zoneId)}?name=${encodeURIComponent(item.name)}&type=${encodeURIComponent(item.type || '')}`)
  } else if (zoneId) {
    router.push(`/zones/${encodeURIComponent(zoneId)}`)
  } else if (item.name) {
    router.push(`/zones/${encodeURIComponent(item.name)}`)
  }
}

function onKeydown(e) {
  if (!open.value || allItems.value.length === 0) return
  if (e.key === 'ArrowDown') {
    e.preventDefault()
    highlightIndex.value = Math.min(highlightIndex.value + 1, allItems.value.length - 1)
  } else if (e.key === 'ArrowUp') {
    e.preventDefault()
    highlightIndex.value = Math.max(highlightIndex.value - 1, 0)
  } else if (e.key === 'Enter' && highlightIndex.value >= 0) {
    e.preventDefault()
    navigateTo(allItems.value[highlightIndex.value])
  } else if (e.key === 'Escape') {
    open.value = false
    inputRef.value?.blur()
  }
}

function onClickOutside(e) {
  if (!e.target.closest('[data-globalsearch]')) {
    open.value = false
  }
}

onBeforeUnmount(() => {
  clearTimeout(debounceTimer)
  document.removeEventListener('click', onClickOutside)
})

function init() {
  document.addEventListener('click', onClickOutside)
}

init()
</script>

<template>
  <div data-globalsearch class="relative">
    <div class="relative">
      <input
        ref="inputRef"
        v-model="query"
        type="text"
        :placeholder="t('search.placeholder')"
        class="w-full rounded-lg border border-gray-300 bg-white py-1.5 pl-9 pr-3 text-sm focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500 dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100 lg:w-64"
        @keydown="onKeydown"
        @focus="query && allItems.length > 0 && (open = true)"
      />
      <svg
        class="absolute left-2.5 top-2 h-4 w-4 text-gray-400"
        fill="none"
        viewBox="0 0 24 24"
        stroke="currentColor"
      >
        <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z" />
      </svg>
      <div v-if="loading" class="absolute right-2.5 top-2">
        <svg class="h-4 w-4 animate-spin text-gray-400" fill="none" viewBox="0 0 24 24">
          <circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4" />
          <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4z" />
        </svg>
      </div>
    </div>

    <div
      v-if="open && allItems.length > 0"
      class="absolute top-full left-0 z-50 mt-1 w-full max-w-lg overflow-hidden rounded-lg border border-gray-200 bg-white shadow-lg dark:border-gray-600 dark:bg-gray-800"
    >
      <div class="max-h-80 overflow-y-auto">
        <template v-if="zoneResults.length">
          <div class="border-b border-gray-100 px-3 py-1.5 text-xs font-medium text-gray-500 dark:border-gray-700 dark:text-gray-400">{{ t('nav.zones') }}</div>
          <button
            v-for="(item, idx) in zoneResults"
            :key="'z-' + idx"
            :class="[
              'flex w-full items-center gap-2 px-3 py-2 text-left text-sm hover:bg-gray-50 dark:hover:bg-gray-700',
              allItems.indexOf(item) === highlightIndex && 'bg-blue-50 dark:bg-blue-900/30'
            ]"
            @click="navigateTo(item)"
          >
            <span class="rounded bg-blue-100 px-1.5 py-0.5 text-xs font-medium text-blue-700 dark:bg-blue-900/30 dark:text-blue-400">{{ item.kind || 'Zone' }}</span>
            <span class="font-medium">{{ item.name }}</span>
          </button>
        </template>

        <template v-if="recordResults.length">
          <div class="border-b border-gray-100 px-3 py-1.5 text-xs font-medium text-gray-500 dark:border-gray-700 dark:text-gray-400">{{ t('audit.record') }}</div>
          <button
            v-for="(item, idx) in recordResults"
            :key="'r-' + idx"
            :class="[
              'flex w-full items-center gap-2 px-3 py-2 text-left text-sm hover:bg-gray-50 dark:hover:bg-gray-700',
              allItems.indexOf(item) === highlightIndex && 'bg-blue-50 dark:bg-blue-900/30'
            ]"
            @click="navigateTo(item)"
          >
            <span class="rounded bg-gray-100 px-1.5 py-0.5 text-xs font-medium dark:bg-gray-700">{{ item.type }}</span>
            <span class="font-mono text-sm">{{ item.name }}</span>
            <span v-if="item.content" class="truncate text-xs text-gray-500 dark:text-gray-400">{{ item.content }}</span>
          </button>
        </template>
      </div>
      <div v-if="results?.truncated" class="border-t border-gray-100 px-3 py-1.5 text-xs text-gray-500 dark:border-gray-700 dark:text-gray-400">
        {{ t('search.truncated') }}
      </div>
    </div>

    <div
      v-if="open && query && allItems.length === 0 && !loading"
      class="absolute top-full left-0 z-50 mt-1 w-full max-w-lg rounded-lg border border-gray-200 bg-white p-3 text-center text-sm text-gray-500 shadow-lg dark:border-gray-600 dark:bg-gray-800 dark:text-gray-400"
    >
      {{ t('search.nothing') }}
    </div>
  </div>
</template>
