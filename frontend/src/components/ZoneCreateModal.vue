<script setup>
import { ref, computed } from 'vue'
import { zonesApi } from '../api/index.js'
import { useToastStore } from '../stores/toast.js'
import Modal from './Modal.vue'
import FieldError from './FieldError.vue'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const props = defineProps({
  show: { type: Boolean, default: false }
})

const emit = defineEmits(['close', 'created'])

const toast = useToastStore()
const loading = ref(false)
const name = ref('')
const kind = ref('Native')
const nameservers = ref(['ns1.example.net.', 'ns2.example.net.'])
const masters = ref([''])
const errors = ref({})

function isFqdn(val) {
  if (!val) return false
  const name = val.endsWith('.') ? val.slice(0, -1) : val
  const parts = name.split('.')
  if (parts.length < 2) return false
  return parts.every((p) => /^[a-zA-Z0-9\-]+$/.test(p) && p.length > 0 && p.length <= 63)
}

function validate() {
  errors.value = {}
  if (!name.value) {
    errors.value.name = t('zones.zoneNameRequired')
  } else if (!isFqdn(name.value)) {
    errors.value.name = t('zones.zoneNameInvalid')
  }
  if (nameservers.value.filter((n) => n.trim()).length < 2) {
    errors.value.nameservers = t('zones.nsServersMin')
  }
  return Object.keys(errors.value).length === 0
}

async function handleSubmit() {
  if (!validate()) return
  loading.value = true
  try {
    let zoneName = name.value.trim()
    if (!zoneName.endsWith('.')) zoneName += '.'
    const body = {
      name: zoneName,
      kind: kind.value,
      nameservers: nameservers.value.filter((n) => n.trim()),
      masters: masters.value.filter((n) => n.trim())
    }
    await zonesApi.create(body)
    toast.push({ type: 'success', text: t('zones.created') })
    emit('created')
    emit('close')
    resetForm()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('zones.createError') })
  } finally {
    loading.value = false
  }
}

function resetForm() {
  name.value = ''
  kind.value = 'Native'
  nameservers.value = ['ns1.example.net.', 'ns2.example.net.']
  masters.value = ['']
  errors.value = {}
}

function addNs() {
  nameservers.value.push('')
}

function removeNs(i) {
  nameservers.value.splice(i, 1)
}

function addMaster() {
  masters.value.push('')
}

function removeMaster(i) {
  masters.value.splice(i, 1)
}
</script>

<template>
  <Modal :show="show" :title="t('zones.create')" @close="$emit('close')">
    <form @submit.prevent="handleSubmit" class="space-y-4">
      <div>
        <label class="mb-1 block text-sm font-medium">{{ t('zones.zoneName') }}</label>
        <input
          v-model="name"
          type="text"
          placeholder="example.org"
          class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
        />
        <FieldError :message="errors.name" />
      </div>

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
          {{ loading ? t('common.creating') : t('common.create') }}
        </button>
      </div>
    </form>
  </Modal>
</template>
