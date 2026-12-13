<script setup>
import { ref, computed } from 'vue'
import { templatesApi } from '../api/index.js'
import { useToastStore } from '../stores/toast.js'
import Modal from './Modal.vue'
import FieldError from './FieldError.vue'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const props = defineProps({
  show: { type: Boolean, default: false },
  template: { type: Object, default: null }
})

const emit = defineEmits(['close', 'saved'])

const toast = useToastStore()
const loading = ref(false)

const name = ref('')
const description = ref('')
const kind = ref('Native')
const defaultTtl = ref(3600)
const nameservers = ref(['ns1.example.net.', 'ns2.example.net.'])
const masters = ref([''])
const records = ref([])
const errors = ref({})

const editMode = computed(() => !!props.template)

function resetForm() {
  name.value = ''
  description.value = ''
  kind.value = 'Native'
  defaultTtl.value = 3600
  nameservers.value = ['ns1.example.net.', 'ns2.example.net.']
  masters.value = ['']
  records.value = []
  errors.value = {}
}

function initFromTemplate(t) {
  name.value = t.name || ''
  description.value = t.description || ''
  kind.value = t.kind || 'Native'
  defaultTtl.value = t.default_ttl || 3600
  nameservers.value = t.nameservers?.length ? [...t.nameservers] : ['ns1.example.net.', 'ns2.example.net.']
  masters.value = t.masters?.length ? [...t.masters] : ['']
  records.value = (t.records || []).map((r) => ({ ...r }))
}

function open() {
  if (props.template) {
    initFromTemplate(props.template)
  } else {
    resetForm()
  }
}

function validate() {
  errors.value = {}
  if (!name.value.trim()) errors.value.name = t('tokens.nameRequired')
  if (nameservers.value.filter((n) => n.trim()).length < 2) errors.value.nameservers = t('misc.provide_at_least_two_ns_records')
  return Object.keys(errors.value).length === 0
}

async function handleSubmit() {
  if (!validate()) return
  loading.value = true
  try {
    const body = {
      name: name.value.trim(),
      description: description.value,
      kind: kind.value,
      default_ttl: defaultTtl.value,
      nameservers: nameservers.value.filter((n) => n.trim()),
      masters: kind.value === 'Slave' ? masters.value.filter((m) => m.trim()) : [],
      records: records.value
    }
    if (editMode.value) {
      await templatesApi.update(props.template.id, body)
      toast.push({ type: 'success', text: t('misc.template_updated') })
    } else {
      await templatesApi.create(body)
      toast.push({ type: 'success', text: t('misc.template_created') })
    }
    emit('saved')
    emit('close')
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('misc.failed_to_save_the_template') })
  } finally {
    loading.value = false
  }
}

function addNs() { nameservers.value.push('') }
function removeNs(i) { nameservers.value.splice(i, 1) }
function addMaster() { masters.value.push('') }
function removeMaster(i) { masters.value.splice(i, 1) }

function addRecord() {
  records.value.push({ name: '@', type: 'A', ttl: defaultTtl.value, content: '', disabled: false })
}
function removeRecord(i) {
  records.value.splice(i, 1)
}

defineExpose({ open })
</script>

<template>
  <Modal :show="show" :title="editMode ? t('misc2.m_edit_template') : t('templates.create')" max-width="max-w-2xl" @close="$emit('close')">
    <form @submit.prevent="handleSubmit" class="space-y-4">
      <div>
        <label class="mb-1 block text-sm font-medium">{{ t('tokens.name') }}</label>
        <input
          v-model="name"
          type="text"
          class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
        />
        <FieldError :message="errors.name" />
      </div>

      <div>
        <label class="mb-1 block text-sm font-medium">{{ t('groups.description') }}</label>
        <input
          v-model="description"
          type="text"
          class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
        />
      </div>

      <div class="grid grid-cols-2 gap-4">
        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('zones.kind') }}</label>
          <select
            v-model="kind"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          >
            <option value="Native">Native</option>
            <option value="Master">Master</option>
            <option value="Slave">Slave</option>
          </select>
        </div>
        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('misc.default_ttl') }}</label>
          <input
            v-model.number="defaultTtl"
            type="number"
            min="30"
            max="604800"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
        </div>
      </div>

      <div>
        <label class="mb-1 block text-sm font-medium">{{ t('zones.nsServers') }}</label>
        <div v-for="(ns, i) in nameservers" :key="i" class="mb-2 flex gap-2">
          <input
            v-model="nameservers[i]"
            type="text"
            placeholder="ns1.example.net."
            class="flex-1 rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
          <button
            v-if="nameservers.length > 1"
            type="button"
            class="rounded px-2 text-red-500 hover:bg-red-50 dark:hover:bg-red-900/30"
            @click="removeNs(i)"
          >
            &times;
          </button>
        </div>
        <button type="button" class="text-sm text-blue-600 hover:underline" @click="addNs">{{ t('zones.addNs') }}</button>
        <FieldError :message="errors.nameservers" />
      </div>

      <div v-if="kind === 'Slave'">
        <label class="mb-1 block text-sm font-medium">Masters</label>
        <div v-for="(m, i) in masters" :key="i" class="mb-2 flex gap-2">
          <input
            v-model="masters[i]"
            type="text"
            placeholder="192.168.1.1"
            class="flex-1 rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
          <button
            v-if="masters.length > 1"
            type="button"
            class="rounded px-2 text-red-500 hover:bg-red-50 dark:hover:bg-red-900/30"
            @click="removeMaster(i)"
          >
            &times;
          </button>
        </div>
        <button type="button" class="text-sm text-blue-600 hover:underline" @click="addMaster">{{ t('misc.add_master') }}</button>
      </div>

      <!-- Records editor -->
      <div>
        <div class="mb-2 flex items-center justify-between">
          <label class="text-sm font-medium">{{ t('misc.template_records') }}</label>
          <button type="button" class="text-sm text-blue-600 hover:underline" @click="addRecord">{{ t('misc.add_record') }}</button>
        </div>
        <div v-if="records.length === 0" class="rounded border border-dashed border-gray-300 p-4 text-center text-sm text-gray-500 dark:border-gray-600">
          {{ t('misc.no_records') }}
        </div>
        <div v-for="(rec, i) in records" :key="i" class="mb-2 flex items-center gap-2 rounded border border-gray-200 p-2 dark:border-gray-700">
          <input
            v-model="rec.name"
            type="text"
            :placeholder="t('misc.name')"
            class="w-28 rounded border border-gray-300 px-2 py-1 text-xs dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
          <select
            v-model="rec.type"
            class="w-20 rounded border border-gray-300 px-2 py-1 text-xs dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          >
            <option>A</option>
            <option>AAAA</option>
            <option>CNAME</option>
            <option>MX</option>
            <option>NS</option>
            <option>TXT</option>
            <option>SRV</option>
            <option>CAA</option>
            <option>PTR</option>
            <option>SOA</option>
          </select>
          <input
            v-model.number="rec.ttl"
            type="number"
            placeholder="TTL"
            class="w-16 rounded border border-gray-300 px-2 py-1 text-xs dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
          <input
            v-model="rec.content"
            type="text"
            :placeholder="t('misc.value')"
            class="flex-1 rounded border border-gray-300 px-2 py-1 text-xs dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
          <button
            type="button"
            class="rounded px-1 text-red-500 hover:bg-red-50 dark:hover:bg-red-900/30"
            @click="removeRecord(i)"
          >
            &times;
          </button>
        </div>
      </div>

      <div class="flex justify-end gap-2 pt-2">
        <button
          type="button"
          class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700"
          @click="$emit('close')"
        >
          {{ t('common.cancel') }}
        </button>
        <button
          type="submit"
          :disabled="loading"
          class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
        >
          {{ loading ? t('common.saving') : t('common.save') }}
        </button>
      </div>
    </form>
  </Modal>
</template>
