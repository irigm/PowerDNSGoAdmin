<script setup>
import { ref, onMounted, computed } from 'vue'
import { serverApi, notificationsApi } from '../api/index.js'
import { useToastStore } from '../stores/toast.js'
import { useCapabilitiesStore } from '../stores/capabilities.js'
import AppLayout from '../components/AppLayout.vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import Modal from '../components/Modal.vue'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const toast = useToastStore()
const caps = useCapabilitiesStore()

const stats = ref(null)
const config = ref(null)
const loading = ref(true)
const loadingConfig = ref(false)
const activeTab = ref('stats')
const itemsFilter = ref('')
const ringsOpen = ref(false)

const showFlushDialog = ref(false)
const flushDomain = ref('')
const flushing = ref(false)

const showTestEmailDialog = ref(false)
const testEmail = ref('')
const sendingTestEmail = ref(false)

function formatUptime(seconds) {
  if (seconds == null || seconds === '') return '-'
  const s = Math.floor(Number(seconds))
  const d = Math.floor(s / 86400)
  const h = Math.floor((s % 86400) / 3600)
  const m = Math.floor((s % 3600) / 60)
  if (d > 0) return t('misc2.m_d_d_h_h_m_m', { d: d, h: h, m: m })
  if (h > 0) return t('misc2.m_h_h_m_m', { h: h, m: m })
  return t('misc2.m_m_m', { m: m })
}

function fmt(val) {
  if (val == null || val === '') return '-'
  return val
}

function fmtPct(val) {
  if (val == null || val === '') return '-'
  return val + '%'
}

function fmtNum(val) {
  if (val == null || val === '') return '-'
  return Number(val).toLocaleString('ru-RU')
}

const highlight = computed(() => stats.value?.highlight || {})
const queriesByType = computed(() => stats.value?.queries_by_type || [])
const items = computed(() => {
  const list = stats.value?.items || []
  if (!itemsFilter.value) return list
  const q = itemsFilter.value.toLowerCase()
  return list.filter((i) => i.name.toLowerCase().includes(q) || String(i.value).toLowerCase().includes(q))
})
const rings = computed(() => stats.value?.rings || [])

const configSettings = computed(() => config.value?.settings || [])

async function fetchStats() {
  loading.value = true
  try {
    stats.value = await serverApi.statistics(ringsOpen.value)
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('misc2.m_failed_to_load_statistics') })
  } finally {
    loading.value = false
  }
}

async function fetchConfig() {
  loadingConfig.value = true
  try {
    config.value = await serverApi.config()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('misc2.m_failed_to_load_configuration') })
  } finally {
    loadingConfig.value = false
  }
}

async function handleFlush() {
  flushing.value = true
  try {
    await serverApi.flushCache(flushDomain.value || undefined)
    toast.push({ type: 'success', text: t('monitor.cacheFlushed') })
    showFlushDialog.value = false
    flushDomain.value = ''
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('monitor.flushError') })
  } finally {
    flushing.value = false
  }
}

function switchTab(tab) {
  activeTab.value = tab
  if (tab === 'config' && !config.value) {
    fetchConfig()
  }
}

async function handleSendTestEmail() {
  if (!testEmail.value.trim()) return
  sendingTestEmail.value = true
  try {
    const result = await notificationsApi.test(testEmail.value.trim())
    toast.push({ type: 'success', text: t('monitor.testEmailSent', { to: result.to || testEmail.value }) })
    showTestEmailDialog.value = false
    testEmail.value = ''
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('monitor.testEmailError') })
  } finally {
    sendingTestEmail.value = false
  }
}

onMounted(fetchStats)
</script>

<template>
  <AppLayout>
    <div class="space-y-6">
      <div class="flex items-center justify-between">
        <h1 class="text-2xl font-bold">{{ t('nav.monitor') }}</h1>
        <div class="flex gap-2">
          <button
            class="rounded-lg border border-gray-300 px-3 py-2 text-sm hover:bg-gray-100 dark:border-gray-600 dark:hover:bg-gray-700"
            @click="fetchStats"
          >
            {{ t('common.refresh') }}
          </button>
          <button
            v-if="caps.enabled('cache_flush')"
            class="rounded-lg bg-orange-600 px-3 py-2 text-sm font-medium text-white hover:bg-orange-700"
            @click="showFlushDialog = true"
          >
            {{ t('monitor.flushCache') }}
          </button>
          <button
            v-if="caps.enabled('smtp')"
            class="rounded-lg border border-gray-300 px-3 py-2 text-sm hover:bg-gray-100 dark:border-gray-600 dark:hover:bg-gray-700"
            @click="showTestEmailDialog = true"
          >
            {{ t('monitor.testEmail') }}
          </button>
        </div>
      </div>

      <!-- Tabs -->
      <div class="flex gap-1 rounded-lg border border-gray-200 p-1 dark:border-gray-700">
        <button
          :class="[
            'rounded px-4 py-2 text-sm font-medium',
            activeTab === 'stats' ? 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-600 hover:bg-gray-100 dark:text-gray-400 dark:hover:bg-gray-700'
          ]"
          @click="switchTab('stats')"
        >
          {{ t('monitor.stats') }}
        </button>
        <button
          v-if="caps.enabled('config')"
          :class="[
            'rounded px-4 py-2 text-sm font-medium',
            activeTab === 'config' ? 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-600 hover:bg-gray-100 dark:text-gray-400 dark:hover:bg-gray-700'
          ]"
          @click="switchTab('config')"
        >
          {{ t('monitor.config') }}
        </button>
      </div>

      <!-- Stats Tab -->
      <template v-if="activeTab === 'stats'">
        <div v-if="loading">
          <LoadingSkeleton :rows="3" :cols="4" />
        </div>
        <template v-else-if="stats">
          <!-- Highlight cards -->
          <div class="grid grid-cols-2 gap-4 md:grid-cols-3 lg:grid-cols-5">
            <div class="rounded-lg border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-800">
              <div class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('monitor.uptime') }}</div>
              <div class="mt-1 text-xl font-bold">{{ formatUptime(highlight.uptime) }}</div>
            </div>
            <div class="rounded-lg border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-800">
              <div class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('monitor.latency') }}</div>
              <div class="mt-1 text-xl font-bold">{{ highlight.latency != null ? highlight.latency + t('monitor.ms') : '-' }}</div>
            </div>
            <div class="rounded-lg border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-800">
              <div class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('monitor.queue') }}</div>
              <div class="mt-1 text-xl font-bold">{{ fmtNum(highlight.qsize) }}</div>
            </div>
            <div class="rounded-lg border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-800">
              <div class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('monitor.udpQueries') }}</div>
              <div class="mt-1 text-xl font-bold">{{ fmtNum(highlight.udp_queries) }}</div>
            </div>
            <div class="rounded-lg border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-800">
              <div class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('monitor.tcpQueries') }}</div>
              <div class="mt-1 text-xl font-bold">{{ fmtNum(highlight.tcp_queries) }}</div>
            </div>
            <div class="rounded-lg border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-800">
              <div class="text-xs font-medium text-gray-500 dark:text-gray-400">Packetcache Hitrate</div>
              <div class="mt-1 text-xl font-bold">{{ fmtPct(highlight.packetcache_hitrate) }}</div>
            </div>
            <div class="rounded-lg border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-800">
              <div class="text-xs font-medium text-gray-500 dark:text-gray-400">Querycache Hitrate</div>
              <div class="mt-1 text-xl font-bold">{{ fmtPct(highlight.querycache_hitrate) }}</div>
            </div>
            <div class="rounded-lg border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-800">
              <div class="text-xs font-medium text-gray-500 dark:text-gray-400">Servfail</div>
              <div class="mt-1 text-xl font-bold">{{ fmtNum(highlight.servfail) }}</div>
            </div>
            <div class="rounded-lg border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-800">
              <div class="text-xs font-medium text-gray-500 dark:text-gray-400">NXDOMAIN</div>
              <div class="mt-1 text-xl font-bold">{{ fmtNum(highlight.nxdomain) }}</div>
            </div>
            <div class="rounded-lg border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-800">
              <div class="text-xs font-medium text-gray-500 dark:text-gray-400">Recursing</div>
              <div class="mt-1 text-xl font-bold">{{ fmtNum(highlight.recursing) }}</div>
            </div>
          </div>

          <!-- Queries by type -->
          <div v-if="queriesByType.length" class="rounded-lg border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-800">
            <h3 class="mb-3 font-semibold">{{ t('monitor.queriesByType') }}</h3>
            <div class="space-y-2">
              <div v-for="q in queriesByType" :key="q.type" class="flex items-center gap-3">
                <span class="w-16 text-sm font-medium">{{ q.type }}</span>
                <div class="flex-1 overflow-hidden rounded-full bg-gray-200 dark:bg-gray-700">
                  <div
                    class="h-4 rounded-full bg-blue-500"
                    :style="{ width: Math.min((q.count / Math.max(...queriesByType.map(x => x.count), 1)) * 100, 100) + '%' }"
                  />
                </div>
                <span class="w-20 text-right text-sm text-gray-600 dark:text-gray-400">{{ fmtNum(q.count) }}</span>
              </div>
            </div>
          </div>

          <!-- Items table -->
          <div class="rounded-lg border border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800">
            <div class="border-b border-gray-200 p-4 dark:border-gray-700">
              <input
                v-model="itemsFilter"
                type="text"
                :placeholder="t('monitor.filter')"
                class="w-full max-w-xs rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
              />
            </div>
            <div class="overflow-x-auto">
              <table class="w-full text-left text-sm">
                <thead>
                  <tr class="border-b border-gray-200 dark:border-gray-700">
                    <th class="px-4 py-3 font-medium">{{ t('monitor.param') }}</th>
                    <th class="px-4 py-3 font-medium">{{ t('monitor.value') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-if="items.length === 0">
                    <td colspan="2" class="px-4 py-8 text-center text-gray-500">{{ t('common.noData') }}</td>
                  </tr>
                  <tr
                    v-for="item in items"
                    :key="item.name"
                    class="border-b border-gray-100 dark:border-gray-800"
                  >
                    <td class="px-4 py-2 font-medium">{{ item.name }}</td>
                    <td class="px-4 py-2 font-mono text-sm">{{ fmt(item.value) }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>

          <!-- Rings -->
          <div v-if="rings.length" class="rounded-lg border border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800">
            <button
              class="flex w-full items-center justify-between p-4 text-left font-semibold"
              @click="ringsOpen = !ringsOpen; if (ringsOpen && !stats.rings?.length) fetchStats()"
            >
              <span>Ring buffers</span>
              <svg
                class="h-5 w-5 transition-transform"
                :class="ringsOpen ? 'rotate-180' : ''"
                fill="none"
                viewBox="0 0 24 24"
                stroke="currentColor"
              >
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7" />
              </svg>
            </button>
            <div v-if="ringsOpen" class="border-t border-gray-200 p-4 dark:border-gray-700">
              <div v-for="ring in rings" :key="ring.name" class="mb-4">
                <h4 class="mb-2 text-sm font-medium">{{ ring.name }} (size: {{ ring.size }})</h4>
                <div class="overflow-x-auto rounded bg-gray-50 p-3 dark:bg-gray-900/50">
                  <pre class="max-h-48 overflow-auto text-xs">{{ JSON.stringify(ring.entries, null, 2) }}</pre>
                </div>
              </div>
            </div>
          </div>
        </template>
      </template>

      <!-- Config Tab -->
      <template v-if="activeTab === 'config'">
        <div v-if="loadingConfig">
          <LoadingSkeleton :rows="10" :cols="3" />
        </div>
        <div v-else class="rounded-lg border border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800">
          <div class="overflow-x-auto">
            <table class="w-full text-left text-sm">
              <thead>
                <tr class="border-b border-gray-200 dark:border-gray-700">
                  <th class="px-4 py-3 font-medium">{{ t('monitor.param') }}</th>
                  <th class="px-4 py-3 font-medium">{{ t('zones.kind') }}</th>
                  <th class="px-4 py-3 font-medium">{{ t('monitor.value') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-if="configSettings.length === 0">
                  <td colspan="3" class="px-4 py-8 text-center text-gray-500">{{ t('common.noData') }}</td>
                </tr>
                <tr
                  v-for="s in configSettings"
                  :key="s.name"
                  class="border-b border-gray-100 dark:border-gray-800"
                >
                  <td class="px-4 py-2 font-medium">{{ s.name }}</td>
                  <td class="px-4 py-2 text-xs text-gray-500 dark:text-gray-400">{{ s.type }}</td>
                  <td class="px-4 py-2 font-mono text-sm">
                    {{ typeof s.value === 'object' ? JSON.stringify(s.value) : s.value }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </template>
    </div>

    <!-- Flush Dialog -->
    <ConfirmDialog
      :show="showFlushDialog"
      :title="t('monitor.flushCache')"
      :message="t('monitor.flushMessage')"
      :confirm-text="t('monitor.flushConfirm')"
      :loading="flushing"
      @confirm="handleFlush"
      @cancel="showFlushDialog = false"
    >
      <div class="mb-4">
        <input
          v-model="flushDomain"
          type="text"
          :placeholder="t('misc2.m_example_org_optional')"
          class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
        />
      </div>
    </ConfirmDialog>

    <Modal :show="showTestEmailDialog" :title="t('monitor.testEmail')" @close="showTestEmailDialog = false">
      <div class="space-y-4">
        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('monitor.testEmailRecipient') }}</label>
          <input
            v-model="testEmail"
            type="email"
            placeholder="admin@example.org"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
            @keydown.enter="handleSendTestEmail"
          />
        </div>
        <div class="flex justify-end gap-2">
          <button
            class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700"
            @click="showTestEmailDialog = false"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            :disabled="!testEmail.trim() || sendingTestEmail"
            class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
            @click="handleSendTestEmail"
          >
            {{ sendingTestEmail ? t('monitor.sending') : t('monitor.send') }}
          </button>
        </div>
      </div>
    </Modal>
  </AppLayout>
</template>
