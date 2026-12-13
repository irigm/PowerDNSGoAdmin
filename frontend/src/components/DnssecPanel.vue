<script setup>
import { ref, onMounted, watch, computed } from 'vue'
import { dnssecApi, zoneOpsApi } from '../api/index.js'
import { useToastStore } from '../stores/toast.js'
import { useCapabilitiesStore } from '../stores/capabilities.js'
import CryptoKeyTable from './CryptoKeyTable.vue'
import DsRecordsCard from './DsRecordsCard.vue'
import Modal from './Modal.vue'
import ConfirmDialog from './ConfirmDialog.vue'
import FieldError from './FieldError.vue'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const props = defineProps({
  zoneId: { type: String, required: true },
  zone: { type: Object, default: null }
})

const emit = defineEmits(['updated'])

const toast = useToastStore()
const caps = useCapabilitiesStore()

const dnssecData = ref(null)
const loading = ref(true)
const publishedSupported = computed(() => dnssecData.value?.published_supported || caps.enabled('dnssec_published'))

const showAddKey = ref(false)
const addKeyType = ref('csk')
const addAlgorithm = ref('')
const addBits = ref('')
const addActive = ref(true)
const addLoading = ref(false)

const algorithms = [
  { value: '', label: t('dnssec.defaultServer') },
  { value: 'ecdsap256sha256', label: 'ECDSA P-256 / SHA-256' },
  { value: 'ecdsap384sha384', label: 'ECDSA P-384 / SHA-384' },
  { value: 'ed25519', label: 'Ed25519' },
  { value: 'rsasha256', label: 'RSA-SHA256' },
  { value: 'rsasha512', label: 'RSA-SHA512' }
]

async function fetchData() {
  loading.value = true
  try {
    dnssecData.value = await dnssecApi.get(props.zoneId)
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('dnssec.loadError') })
  } finally {
    loading.value = false
  }
}

onMounted(fetchData)
watch(() => props.zoneId, fetchData)

async function handleCreateKey() {
  addLoading.value = true
  try {
    const body = { keytype: addKeyType.value, active: addActive.value }
    if (addAlgorithm.value) body.algorithm = addAlgorithm.value
    if (addBits.value) body.bits = Number(addBits.value)
    await dnssecApi.createKey(props.zoneId, body)
    toast.push({ type: 'success', text: t('tsig.created') })
    showAddKey.value = false
    await fetchData()
    emit('updated')
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('tsig.createError') })
  } finally {
    addLoading.value = false
  }
}

async function toggleActive(k) {
  try {
    await dnssecApi.updateKey(props.zoneId, k.id, { active: !k.active })
    await fetchData()
    emit('updated')
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('dnssec.updateError') })
  }
}

async function togglePublished(k) {
  try {
    await dnssecApi.updateKey(props.zoneId, k.id, { published: !k.published })
    await fetchData()
    emit('updated')
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('dnssec.updateError') })
  }
}

async function handleDeleteKey(k) {
  try {
    await dnssecApi.deleteKey(props.zoneId, k.id)
    toast.push({ type: 'success', text: t('tsig.deleted') })
    await fetchData()
    emit('updated')
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('tsig.deleteError') })
  }
}

async function handleRectify() {
  try {
    await zoneOpsApi.rectify(props.zoneId)
    toast.push({ type: 'success', text: t('dnssec.rectifyDone') })
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('zone.rectifyError') })
  }
}
</script>

<template>
  <div class="space-y-4">
    <div v-if="loading" class="text-sm text-gray-500">{{ t('common.loading') }}</div>

    <template v-else-if="dnssecData">
      <!-- DNSSEC not supported -->
      <div v-if="!caps.enabled('dnssec')" class="rounded-lg bg-yellow-50 p-4 text-sm text-yellow-800 dark:bg-yellow-900/30 dark:text-yellow-300">
        {{ t('dnssec.notSupported') }}
      </div>

      <!-- DNSSEC выключен в конфигурации самого сервера -->
      <div
        v-else-if="dnssecData.server_dnssec_enabled === false"
        class="rounded-lg bg-red-50 p-4 text-sm text-red-800 dark:bg-red-900/30 dark:text-red-300"
      >
        <p class="font-semibold">{{ t('dnssec.disabledOnServer') }}</p>
        <p class="mt-1">
          {{ t('dnssec.enableHintLead') }}
          <code class="font-mono">dnssec=yes</code> {{ t('dnssec.enableHintGsqlite') }}
          <code class="font-mono">gsqlite3-dnssec=yes</code>{{ t('dnssec.enableHintTail') }}
          <code class="font-mono">pdns.conf</code>{{ t('dnssec.enableHintDb') }}
          <code class="font-mono">pdnsutil</code>{{ t('dnssec.enableHintRestart') }}
        </p>
      </div>

      <!-- DNSSEC не активирован для зоны -->
      <div v-else-if="!dnssecData.enabled" class="rounded-lg bg-yellow-50 p-4 text-sm text-yellow-800 dark:bg-yellow-900/30 dark:text-yellow-300">
        {{ t('dnssec.notActivated') }}
      </div>

      <template v-if="caps.enabled('dnssec') && dnssecData.server_dnssec_enabled !== false">
        <div class="flex items-center justify-between">
          <h3 class="font-semibold">{{ t('dnssec.keys') }}</h3>
          <div class="flex gap-2">
            <button
              class="rounded border border-gray-300 px-3 py-1.5 text-sm hover:bg-gray-100 dark:border-gray-600 dark:hover:bg-gray-700"
              @click="handleRectify"
            >
              Rectify
            </button>
            <button
              class="rounded bg-blue-600 px-3 py-1.5 text-sm text-white hover:bg-blue-700"
              @click="showAddKey = true"
            >
              {{ t('dnssec.addKey') }}
            </button>
          </div>
        </div>

        <div class="rounded-lg border border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800">
          <CryptoKeyTable
            :keys="dnssecData.keys || []"
            :published-supported="publishedSupported"
            :zone-id="zoneId"
            @toggle-active="toggleActive"
            @toggle-published="togglePublished"
            @delete="handleDeleteKey"
          />
        </div>

        <DsRecordsCard
          :ds="dnssecData.ds || []"
          :cds="dnssecData.cds || []"
        />
      </template>
    </template>

    <!-- Add Key Modal -->
    <Modal :show="showAddKey" :title="t('dnssec.addDnssecKey')" @close="showAddKey = false">
      <form @submit.prevent="handleCreateKey" class="space-y-4">
        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('dnssec.keyType') }}</label>
          <select
            v-model="addKeyType"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          >
            <option value="ksk">KSK (Key Signing Key)</option>
            <option value="zsk">ZSK (Zone Signing Key)</option>
            <option value="csk">CSK (Combined Signing Key)</option>
          </select>
        </div>

        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('dnssec.algorithm') }}</label>
          <select
            v-model="addAlgorithm"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          >
            <option v-for="a in algorithms" :key="a.value" :value="a.value">{{ a.label }}</option>
          </select>
        </div>

        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('dnssec.bits') }}</label>
          <input
            v-model="addBits"
            type="number"
            min="512"
            max="4096"
            :placeholder="t('dnssec.bitsHint')"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
        </div>

        <div>
          <label class="flex items-center gap-2">
            <input v-model="addActive" type="checkbox" class="rounded" />
            <span class="text-sm">{{ t('dnssec.active') }}</span>
          </label>
        </div>

        <div class="flex justify-end gap-2 pt-2">
          <button
            type="button"
            class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700"
            @click="showAddKey = false"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            type="submit"
            :disabled="addLoading"
            class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
          >
            {{ addLoading ? t('common.creating') : t('common.create') }}
          </button>
        </div>
      </form>
    </Modal>
  </div>
</template>
