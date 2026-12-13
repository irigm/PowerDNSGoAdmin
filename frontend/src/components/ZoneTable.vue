<script setup>
import { useRouter } from 'vue-router'
import { useCapabilitiesStore } from '../stores/capabilities.js'
import { zoneOpsApi } from '../api/index.js'
import { useToastStore } from '../stores/toast.js'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

defineProps({
  zones: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false }
})

const emit = defineEmits(['delete'])
const router = useRouter()
const caps = useCapabilitiesStore()
const toast = useToastStore()

function kindBadge(kind) {
  const map = {
    Native: 'bg-green-100 text-green-800 dark:bg-green-900/30 dark:text-green-400',
    Master: 'bg-blue-100 text-blue-800 dark:bg-blue-900/30 dark:text-blue-400',
    Slave: 'bg-orange-100 text-orange-800 dark:bg-orange-900/30 dark:text-orange-400'
  }
  return map[kind] || 'bg-gray-100 text-gray-800'
}

async function handleExport(zone, e) {
  e.stopPropagation()
  try {
    await zoneOpsApi.exportZone(zone.id)
  } catch (err) {
    toast.push({ type: 'error', text: err.response?.data?.error || t('zone.exportError') })
  }
}
</script>

<template>
  <div class="overflow-x-auto">
    <table class="w-full text-left text-sm">
      <thead>
        <tr class="border-b border-gray-200 dark:border-gray-700">
          <th class="px-4 py-3 font-medium">{{ t('tokens.name') }}</th>
          <th class="px-4 py-3 font-medium">{{ t('zones.kind') }}</th>
          <th class="px-4 py-3 font-medium">Serial</th>
          <th class="px-4 py-3 font-medium">{{ t('misc.records') }}</th>
          <th class="px-4 py-3 font-medium">DNSSEC</th>
          <th class="px-4 py-3 font-medium">{{ t('common.actions') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-if="loading">
          <td colspan="6" class="px-4 py-8 text-center text-gray-500">{{ t('common.loading') }}</td>
        </tr>
        <tr v-else-if="zones.length === 0">
          <td colspan="6" class="px-4 py-8 text-center text-gray-500">{{ t('misc.no_zones_found') }}</td>
        </tr>
        <tr
          v-for="zone in zones"
          :key="zone.id"
          class="cursor-pointer border-b border-gray-100 hover:bg-gray-50 dark:border-gray-800 dark:hover:bg-gray-800/50"
          @click="router.push('/zones/' + encodeURIComponent(zone.id))"
        >
          <td class="px-4 py-3">
            <span class="font-medium text-blue-600 hover:underline dark:text-blue-400">{{ zone.name }}</span>
          </td>
          <td class="px-4 py-3">
            <span :class="['rounded-full px-2 py-0.5 text-xs font-medium', kindBadge(zone.kind)]">
              {{ zone.kind }}
            </span>
          </td>
          <td class="px-4 py-3">{{ zone.serial }}</td>
          <td class="px-4 py-3">{{ zone.record_count < 0 ? '—' : zone.record_count }}</td>
          <td class="px-4 py-3">
            <span
              v-if="zone.dnssec"
              class="rounded-full bg-purple-100 px-2 py-0.5 text-xs font-medium text-purple-800 dark:bg-purple-900/30 dark:text-purple-400"
            >
              DNSSEC
            </span>
            <span v-else class="text-gray-400">-</span>
          </td>
          <td class="px-4 py-3">
            <div class="flex gap-1">
              <button
                v-if="caps.enabled('zone_export')"
                class="rounded px-2 py-1 text-sm text-green-600 hover:bg-green-50 dark:text-green-400 dark:hover:bg-green-900/30"
                @click="handleExport(zone, $event)"
              >
                {{ t('zone.export') }}
              </button>
              <button
                class="rounded px-2 py-1 text-sm text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-900/30"
                @click.stop="$emit('delete', zone)"
              >
                {{ t('common.delete') }}
              </button>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
