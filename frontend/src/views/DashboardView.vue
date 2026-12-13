<script setup>
import { ref, computed, onMounted, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from '../i18n/index.js'
import { zonesApi, zoneOpsApi, toolsApi, templatesApi } from '../api/index.js'
import { useToastStore } from '../stores/toast.js'
import { useCapabilitiesStore } from '../stores/capabilities.js'
import { useAuthStore } from '../stores/auth.js'
import AppLayout from '../components/AppLayout.vue'
import ZoneTable from '../components/ZoneTable.vue'
import ZoneCreateModal from '../components/ZoneCreateModal.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import SearchInput from '../components/SearchInput.vue'
import Modal from '../components/Modal.vue'
const { t } = useI18n()

const toast = useToastStore()
const caps = useCapabilitiesStore()
const auth = useAuthStore()
const router = useRouter()
const zones = ref([])
const loading = ref(true)
const search = ref('')
const showCreateModal = ref(false)
const showDeleteDialog = ref(false)
const deletingZone = ref(null)
const deleteInput = ref('')
const deleting = ref(false)

let searchTimeout = null

async function fetchZones() {
  loading.value = true
  try {
    zones.value = await zonesApi.list(search.value)
  } catch (e) {
    const msg = e.response?.data?.error || ''
    if (e.response?.status === 403 && msg.includes(t('misc2.m_no_access_to_the_zone'))) {
      toast.push({ type: 'error', text: msg })
      router.push('/')
    } else {
      toast.push({ type: 'error', text: msg || t('zones.loadError') })
    }
  } finally {
    loading.value = false
  }
}

onMounted(fetchZones)

watch(search, () => {
  clearTimeout(searchTimeout)
  searchTimeout = setTimeout(fetchZones, 300)
})

function openDeleteDialog(zone) {
  deletingZone.value = zone
  deleteInput.value = ''
  showDeleteDialog.value = true
}

async function handleDelete() {
  if (!deletingZone.value) return
  deleting.value = true
  try {
    await zonesApi.remove(deletingZone.value.id)
    toast.push({ type: 'success', text: t('zones.deleted') })
    showDeleteDialog.value = false
    deletingZone.value = null
    await fetchZones()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('zones.deleteError') })
  } finally {
    deleting.value = false
  }
}

const showImport = ref(false)
const importName = ref('')
const importKind = ref('Native')
const importNs = ref(['ns1.example.net.', 'ns2.example.net.'])
const importFile = ref(null)
const importText = ref('')
const importLoading = ref(false)
const importErrors = ref({})

function openImport() {
  importName.value = ''
  importKind.value = 'Native'
  importNs.value = ['ns1.example.net.', 'ns2.example.net.']
  importFile.value = null
  importText.value = ''
  importErrors.value = {}
  showImport.value = true
}

function handleImportFile(e) {
  const file = e.target.files?.[0]
  if (!file) return
  if (file.size > 5 * 1024 * 1024) {
    toast.push({ type: 'error', text: t('zones.fileTooBig') })
    return
  }
  const reader = new FileReader()
  reader.onload = (ev) => {
    importText.value = ev.target.result
  }
  reader.readAsText(file)
  importFile.value = file
}

function addImportNs() { importNs.value.push('') }
function removeImportNs(i) { importNs.value.splice(i, 1) }

async function handleImport() {
  importErrors.value = {}
  if (!importName.value.trim()) { importErrors.value.name = t('zones.nameRequired'); return }
  if (!importText.value.trim()) { importErrors.value.zone_text = t('zones.zoneContentRequired'); return }

  importLoading.value = true
  try {
    let zoneName = importName.value.trim()
    if (!zoneName.endsWith('.')) zoneName += '.'
    const result = await zoneOpsApi.importZone({
      name: zoneName,
      kind: importKind.value,
      zone_text: importText.value,
      nameservers: importNs.value.filter((n) => n.trim())
    })
    toast.push({ type: 'success', text: t('zones.imported', { n: result.record_count || 0 }) })
    showImport.value = false
    await fetchZones()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('zones.importError') })
  } finally {
    importLoading.value = false
  }
}

const showBulk = ref(false)
const bulkNames = ref('')
const bulkKind = ref('Native')
const bulkNs = ref(['ns1.example.net.', 'ns2.example.net.'])
const bulkTemplateId = ref('')
const bulkTemplateList = ref([])
const bulkLoading = ref(false)
const bulkResults = ref(null)

async function openBulk() {
  bulkNames.value = ''
  bulkKind.value = 'Native'
  bulkNs.value = ['ns1.example.net.', 'ns2.example.net.']
  bulkTemplateId.value = ''
  bulkResults.value = null
  showBulk.value = true
  try {
    bulkTemplateList.value = await templatesApi.list()
  } catch {
    bulkTemplateList.value = []
  }
}

function addBulkNs() { bulkNs.value.push('') }
function removeBulkNs(i) { bulkNs.value.splice(i, 1) }

async function handleBulk() {
  const names = bulkNames.value.split('\n').map((n) => n.trim()).filter(Boolean)
  if (names.length === 0) { toast.push({ type: 'error', text: t('zones.noZoneName') }); return }
  if (names.length > 50) { toast.push({ type: 'error', text: t('zones.maxBulkNames') }); return }

  bulkLoading.value = true
  try {
    const body = {
      names,
      kind: bulkKind.value,
      nameservers: bulkNs.value.filter((n) => n.trim())
    }
    if (bulkTemplateId.value) body.template_id = Number(bulkTemplateId.value)
    const result = await zoneOpsApi.bulkCreate(body)
    bulkResults.value = result.results || []
    toast.push({ type: 'success', text: t('zones.bulkResult', { n: bulkResults.value.length }) })
    await fetchZones()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('zones.bulkError') })
  } finally {
    bulkLoading.value = false
  }
}

const showReverseZone = ref(false)
const reverseInput = ref('')
const reverseLoading = ref(false)
const reverseZoneName = ref('')
const reverseKind = ref('Native')
const reverseNs = ref(['ns1.example.net.', 'ns2.example.net.'])
const reverseStep = ref('input')

function openReverseZone() {
  reverseInput.value = ''
  reverseZoneName.value = ''
  reverseKind.value = 'Native'
  reverseNs.value = ['ns1.example.net.', 'ns2.example.net.']
  reverseStep.value = 'input'
  showReverseZone.value = true
}

async function lookupReverse() {
  if (!reverseInput.value.trim()) return
  reverseLoading.value = true
  try {
    const data = await toolsApi.reverseZone(reverseInput.value.trim())
    reverseZoneName.value = data.zone || ''
    reverseStep.value = 'confirm'
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('zones.reverseResolveError') })
  } finally {
    reverseLoading.value = false
  }
}

function addReverseNs() { reverseNs.value.push('') }
function removeReverseNs(i) { reverseNs.value.splice(i, 1) }

async function createReverseZone() {
  if (!reverseZoneName.value) return
  reverseLoading.value = true
  try {
    let name = reverseZoneName.value.trim()
    if (!name.endsWith('.')) name += '.'
    await zonesApi.create({
      name,
      kind: reverseKind.value,
      nameservers: reverseNs.value.filter((n) => n.trim())
    })
    toast.push({ type: 'success', text: t('zones.reverseCreated') })
    showReverseZone.value = false
    await fetchZones()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('zones.reverseCreateError') })
  } finally {
    reverseLoading.value = false
  }
}
</script>

<template>
  <AppLayout>
    <div class="space-y-4">
      <div class="flex items-center justify-between">
        <h1 class="text-2xl font-bold">{{ t('zones.title') }}</h1>
        <div class="flex flex-wrap gap-2">
          <button
            v-if="caps.enabled('zone_import')"
            class="rounded-lg border border-gray-300 px-3 py-2 text-sm font-medium hover:bg-gray-100 dark:border-gray-600 dark:hover:bg-gray-700"
            @click="openImport"
          >
            {{ t('zones.import') }}
          </button>
          <button
            class="rounded-lg border border-gray-300 px-3 py-2 text-sm font-medium hover:bg-gray-100 dark:border-gray-600 dark:hover:bg-gray-700"
            @click="openBulk"
          >
            {{ t('zones.bulkCreate') }}
          </button>
          <button
            class="rounded-lg border border-gray-300 px-3 py-2 text-sm font-medium hover:bg-gray-100 dark:border-gray-600 dark:hover:bg-gray-700"
            @click="openReverseZone"
          >
            {{ t('zones.createReverse') }}
          </button>
          <button
            class="rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700"
            @click="showCreateModal = true"
          >
            {{ t('zones.create') }}
          </button>
        </div>
      </div>

      <SearchInput v-model="search" :placeholder="t('zones.searchPlaceholder')" />

      <div class="rounded-lg border border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800">
        <ZoneTable :zones="zones" :loading="loading" @delete="openDeleteDialog" />
      </div>

      <div
        v-if="!loading && zones.length === 0 && auth.user && auth.user.all_zones === false && !search"
        class="rounded-lg border border-dashed border-gray-300 p-8 text-center text-sm text-gray-500 dark:border-gray-600"
      >
        {{ t('zones.noAccess') }}
      </div>
    </div>

    <ZoneCreateModal
      :show="showCreateModal"
      @close="showCreateModal = false"
      @created="fetchZones"
    />

    <ConfirmDialog
      :show="showDeleteDialog"
      :title="t('zones.deleteConfirm')"
      :message="t('zones.deleteMessage', { name: deletingZone?.name })"
      :require-input="deletingZone?.name"
      :confirm-input="deleteInput"
      :loading="deleting"
      @update:confirm-input="deleteInput = $event"
      @confirm="handleDelete"
      @cancel="showDeleteDialog = false"
    />

    <!-- Import Modal -->
    <Modal :show="showImport" :title="t('zones.import')" max-width="max-w-2xl" @close="showImport = false">
      <form @submit.prevent="handleImport" class="space-y-4">
        <div class="rounded-lg bg-yellow-50 p-3 text-sm text-yellow-700 dark:bg-yellow-900/30 dark:text-yellow-300">
          {{ t('zones.importWarning') }}
        </div>

        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('zones.zoneName') }}</label>
          <input
            v-model="importName"
            type="text"
            placeholder="example.org"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
          <p v-if="importErrors.name" class="mt-1 text-sm text-red-600">{{ importErrors.name }}</p>
        </div>

        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('zones.kind') }}</label>
          <select
            v-model="importKind"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          >
            <option value="Native">Native</option>
            <option value="Master">Master</option>
            <option value="Slave">Slave</option>
          </select>
        </div>

        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('zones.nsServers') }}</label>
          <div v-for="(ns, i) in importNs" :key="i" class="mb-2 flex gap-2">
            <input
              v-model="importNs[i]"
              type="text"
              placeholder="ns1.example.net."
              class="flex-1 rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
            />
            <button v-if="importNs.length > 1" type="button" class="rounded px-2 text-red-500 hover:bg-red-50 dark:hover:bg-red-900/30" @click="removeImportNs(i)">&times;</button>
          </div>
          <button type="button" class="text-sm text-blue-600 hover:underline" @click="addImportNs">{{ t('zones.addNs') }}</button>
        </div>

        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('zones.zoneFile') }}</label>
          <input
            type="file"
            accept=".txt,.zone,.bind,.cf,.conf"
            class="mb-2 w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
            @change="handleImportFile"
          />
          <p v-if="importErrors.zone_text" class="mt-1 text-sm text-red-600">{{ importErrors.zone_text }}</p>
        </div>

        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('zones.orPasteZone') }}</label>
          <textarea
            v-model="importText"
            rows="12"
            placeholder="$ORIGIN example.org.
@ IN SOA ns1.example.org. hostmaster.example.org. ( ... )"
            class="w-full rounded border border-gray-300 px-3 py-2 font-mono text-xs dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
        </div>

        <div class="flex justify-end gap-2 pt-2">
          <button type="button" class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700" @click="showImport = false">{{ t('common.cancel') }}</button>
          <button type="submit" :disabled="importLoading" class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50">
            {{ importLoading ? t('zones.import') + '...' : t('zones.import') }}
          </button>
        </div>
      </form>
    </Modal>

    <!-- Bulk Create Modal -->
    <Modal :show="showBulk" :title="t('zones.bulkCreate') + ' ' + t('zones.title').toLowerCase()" max-width="max-w-2xl" @close="showBulk = false">
      <form @submit.prevent="handleBulk" class="space-y-4">
        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('zones.zoneName') }}</label>
          <textarea
            v-model="bulkNames"
            rows="8"
            placeholder="example.org&#10;example.com&#10;example.net"
            class="w-full rounded border border-gray-300 px-3 py-2 font-mono text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
        </div>

        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('zones.kind') }}</label>
          <select v-model="bulkKind" class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100">
            <option value="Native">Native</option>
            <option value="Master">Master</option>
            <option value="Slave">Slave</option>
          </select>
        </div>

        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('zones.nsServers') }}</label>
          <div v-for="(ns, i) in bulkNs" :key="i" class="mb-2 flex gap-2">
            <input v-model="bulkNs[i]" type="text" placeholder="ns1.example.net." class="flex-1 rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100" />
            <button v-if="bulkNs.length > 1" type="button" class="rounded px-2 text-red-500 hover:bg-red-50 dark:hover:bg-red-900/30" @click="removeBulkNs(i)">&times;</button>
          </div>
          <button type="button" class="text-sm text-blue-600 hover:underline" @click="addBulkNs">{{ t('zones.addNs') }}</button>
        </div>

        <div v-if="bulkTemplateList.length">
          <label class="mb-1 block text-sm font-medium">{{ t('zones.templateOptional') }}</label>
          <select v-model="bulkTemplateId" class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100">
            <option value="">{{ t('zones.noTemplate') }}</option>
            <option v-for="t in bulkTemplateList" :key="t.id" :value="t.id">{{ t.name }}</option>
          </select>
        </div>

        <div v-if="bulkResults" class="rounded-lg border border-gray-200 dark:border-gray-700">
          <table class="w-full text-left text-sm">
            <thead>
              <tr class="border-b border-gray-200 dark:border-gray-700">
                <th class="px-3 py-2 font-medium">{{ t('zones.resultsName') }}</th>
                <th class="px-3 py-2 font-medium">{{ t('zones.resultsStatus') }}</th>
                <th class="px-3 py-2 font-medium">{{ t('zones.resultsError') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(r, i) in bulkResults" :key="i" class="border-b border-gray-100 dark:border-gray-800">
                <td class="px-3 py-2 font-mono text-sm">{{ r.name }}</td>
                <td class="px-3 py-2">
                  <span :class="[
                    'rounded-full px-2 py-0.5 text-xs font-medium',
                    r.status === 'created' ? 'bg-green-100 text-green-800 dark:bg-green-900/30 dark:text-green-400' : 'bg-red-100 text-red-800 dark:bg-red-900/30 dark:text-red-400'
                  ]">{{ r.status === 'created' ? t('zones.resultsCreated') : t('common.error') }}</span>
                </td>
                <td class="px-3 py-2 text-xs text-red-600 dark:text-red-400">{{ r.error || '-' }}</td>
              </tr>
            </tbody>
          </table>
        </div>

        <div class="flex justify-end gap-2 pt-2">
          <button type="button" class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700" @click="showBulk = false">{{ t('common.close') }}</button>
          <button type="submit" :disabled="bulkLoading" class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50">
            {{ bulkLoading ? t('common.creating') : t('common.create') }}
          </button>
        </div>
      </form>
    </Modal>

    <!-- Reverse Zone Modal -->
    <Modal :show="showReverseZone" :title="t('zones.createReverse')" @close="showReverseZone = false">
      <div class="space-y-4">
        <template v-if="reverseStep === 'input'">
          <div>
            <label class="mb-1 block text-sm font-medium">{{ t('zones.ipOrCidr') }}</label>
            <input
              v-model="reverseInput"
              type="text"
              placeholder="192.168.1.0/24 or 2001:db8::/32"
              class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
            />
          </div>
          <div class="flex justify-end">
            <button
              :disabled="!reverseInput.trim() || reverseLoading"
              class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
              @click="lookupReverse"
            >
              {{ reverseLoading ? t('zones.resolving') : t('zones.next') }}
            </button>
          </div>
        </template>

        <template v-else>
          <div class="rounded-lg bg-blue-50 p-3 text-sm text-blue-700 dark:bg-blue-900/20 dark:text-blue-400">
            {{ t('zones.reverseZone') }}: <strong>{{ reverseZoneName }}</strong>
          </div>

          <div>
            <label class="mb-1 block text-sm font-medium">{{ t('zones.kind') }}</label>
            <select v-model="reverseKind" class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100">
              <option value="Native">Native</option>
              <option value="Master">Master</option>
              <option value="Slave">Slave</option>
            </select>
          </div>

          <div>
            <label class="mb-1 block text-sm font-medium">{{ t('zones.nsServers') }}</label>
            <div v-for="(ns, i) in reverseNs" :key="i" class="mb-2 flex gap-2">
              <input v-model="reverseNs[i]" type="text" placeholder="ns1.example.net." class="flex-1 rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100" />
              <button v-if="reverseNs.length > 1" type="button" class="rounded px-2 text-red-500 hover:bg-red-50 dark:hover:bg-red-900/30" @click="removeReverseNs(i)">&times;</button>
            </div>
            <button type="button" class="text-sm text-blue-600 hover:underline" @click="addReverseNs">{{ t('zones.addNs') }}</button>
          </div>

          <div class="flex justify-end gap-2">
            <button class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700" @click="reverseStep = 'input'">{{ t('common.back') }}</button>
            <button
              :disabled="reverseLoading"
              class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
              @click="createReverseZone"
            >
              {{ reverseLoading ? t('common.creating') : t('common.create') }}
            </button>
          </div>
        </template>
      </div>
    </Modal>
  </AppLayout>
</template>
