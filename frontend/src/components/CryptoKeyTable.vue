<script setup>
import { ref } from 'vue'
import { useToastStore } from '../stores/toast.js'
import ConfirmDialog from './ConfirmDialog.vue'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const props = defineProps({
  keys: { type: Array, default: () => [] },
  publishedSupported: { type: Boolean, default: false },
  zoneId: { type: String, default: '' }
})

const emit = defineEmits(['toggle-active', 'toggle-published', 'delete', 'refresh'])

const toast = useToastStore()

const showDeleteDialog = ref(false)
const deletingKey = ref(null)
const deleting = ref(false)

function keyTypeBadge(keytype) {
  const map = {
    ksk: 'bg-red-100 text-red-800 dark:bg-red-900/30 dark:text-red-400',
    zsk: 'bg-blue-100 text-blue-800 dark:bg-blue-900/30 dark:text-blue-400',
    csk: 'bg-purple-100 text-purple-800 dark:bg-purple-900/30 dark:text-purple-400'
  }
  return map[keytype] || 'bg-gray-100 text-gray-800'
}

function copyToClipboard(text) {
  navigator.clipboard.writeText(text)
  toast.push({ type: 'success', text: t('common.copyToClipboard') })
}

function openDelete(k) {
  deletingKey.value = k
  showDeleteDialog.value = true
}

function handleDelete() {
  emit('delete', deletingKey.value)
  showDeleteDialog.value = false
}
</script>

<template>
  <div>
    <div class="overflow-x-auto">
      <table class="w-full text-left text-sm">
        <thead>
          <tr class="border-b border-gray-200 dark:border-gray-700">
            <th class="px-4 py-3 font-medium">{{ t('zones.kind') }}</th>
            <th class="px-4 py-3 font-medium">{{ t('dnssec.algorithm') }}</th>
            <th class="px-4 py-3 font-medium">Bits</th>
            <th class="px-4 py-3 font-medium">{{ t('dnssec.active') }}</th>
            <th v-if="publishedSupported" class="px-4 py-3 font-medium">Published</th>
            <th class="px-4 py-3 font-medium">{{ t('misc.dnssec_key') }}</th>
            <th class="px-4 py-3 font-medium">DS</th>
            <th class="px-4 py-3 font-medium">{{ t('common.actions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="keys.length === 0">
            <td :colspan="publishedSupported ? 8 : 7" class="px-4 py-8 text-center text-gray-500">
              {{ t('misc.no_keys_found') }}
            </td>
          </tr>
          <tr
            v-for="k in keys"
            :key="k.id"
            class="border-b border-gray-100 dark:border-gray-800"
          >
            <td class="px-4 py-2">
              <span :class="['rounded-full px-2 py-0.5 text-xs font-medium uppercase', keyTypeBadge(k.keytype)]">
                {{ k.keytype }}
              </span>
            </td>
            <td class="px-4 py-2 text-sm">{{ k.algorithm }}</td>
            <td class="px-4 py-2 text-sm">{{ k.bits }}</td>
            <td class="px-4 py-2">
              <button
                class="relative inline-flex h-5 w-9 items-center rounded-full transition-colors"
                :class="k.active ? 'bg-green-500' : 'bg-gray-300 dark:bg-gray-600'"
                @click="emit('toggle-active', k)"
              >
                <span
                  class="inline-block h-3 w-3 transform rounded-full bg-white transition-transform"
                  :class="k.active ? 'translate-x-5' : 'translate-x-1'"
                />
              </button>
            </td>
            <td v-if="publishedSupported" class="px-4 py-2">
              <button
                v-if="k.published != null"
                class="relative inline-flex h-5 w-9 items-center rounded-full transition-colors"
                :class="k.published ? 'bg-blue-500' : 'bg-gray-300 dark:bg-gray-600'"
                @click="emit('toggle-published', k)"
              >
                <span
                  class="inline-block h-3 w-3 transform rounded-full bg-white transition-transform"
                  :class="k.published ? 'translate-x-5' : 'translate-x-1'"
                />
              </button>
              <span v-else class="text-gray-400">-</span>
            </td>
            <td class="px-4 py-2">
              <div v-if="k.dnskey" class="flex items-center gap-1">
                <code class="max-w-[120px] truncate text-xs">{{ k.dnskey }}</code>
                <button
                  class="text-gray-400 hover:text-gray-600 dark:hover:text-gray-300"
                  :title="t('misc.copy_dnskey')"
                  @click="copyToClipboard(k.dnskey)"
                >
                  <svg class="h-3.5 w-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M8 16H6a2 2 0 01-2-2V6a2 2 0 012-2h8a2 2 0 012 2v2m-6 12h8a2 2 0 002-2v-8a2 2 0 00-2-2h-8a2 2 0 00-2 2v8a2 2 0 002 2z" />
                  </svg>
                </button>
              </div>
              <span v-else class="text-gray-400">-</span>
            </td>
            <td class="px-4 py-2">
              <div v-if="k.ds && k.ds.length" class="space-y-1">
                <div v-for="(ds, i) in k.ds" :key="i" class="flex items-center gap-1">
                  <code class="max-w-[120px] truncate text-xs">{{ ds }}</code>
                  <button
                    class="text-gray-400 hover:text-gray-600 dark:hover:text-gray-300"
                    :title="t('misc.copy_ds')"
                    @click="copyToClipboard(ds)"
                  >
                    <svg class="h-3.5 w-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                      <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M8 16H6a2 2 0 01-2-2V6a2 2 0 012-2h8a2 2 0 012 2v2m-6 12h8a2 2 0 002-2v-8a2 2 0 00-2-2h-8a2 2 0 00-2 2v8a2 2 0 002 2z" />
                    </svg>
                  </button>
                </div>
              </div>
              <span v-else class="text-gray-400">-</span>
            </td>
            <td class="px-4 py-2">
              <button
                class="rounded px-2 py-1 text-sm text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-900/30"
                @click="openDelete(k)"
              >
                {{ t('common.delete') }}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <ConfirmDialog
      :show="showDeleteDialog"
      :title="t('dnssec.deleteConfirm')"
      :message="t('misc2.m_delete_dnssec_key_keytype_algo', { keytype: deletingKey?.keytype, algorithm: deletingKey?.algorithm })"
      :confirm-text="t('common.delete')"
      :loading="deleting"
      @confirm="handleDelete"
      @cancel="showDeleteDialog = false"
    />
  </div>
</template>
