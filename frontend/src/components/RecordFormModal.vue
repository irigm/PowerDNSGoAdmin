<script setup>
import { ref, watch, computed } from 'vue'
import { useDnsValidation } from '../composables/useDnsValidation.js'
import { toolsApi } from '../api/index.js'
import { useToastStore } from '../stores/toast.js'
import Modal from './Modal.vue'
import FieldError from './FieldError.vue'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const props = defineProps({
  show: { type: Boolean, default: false },
  record: { type: Object, default: null },
  zoneName: { type: String, default: '' },
  existingRecords: { type: Array, default: () => [] },
  editMode: { type: Boolean, default: false }
})

const emit = defineEmits(['close', 'submit'])
const { validateRecord, resolveRecordName, zoneFqdn } = useDnsValidation()
const toast = useToastStore()

const name = ref('')
const type = ref('A')
const ttl = ref(3600)
const content = ref('')
const disabled = ref(false)
const errors = ref({})
const saving = ref(false)

const ptrIp = ref('')
const ptrLoading = ref(false)

const recordTypes = ['A', 'AAAA', 'CNAME', 'MX', 'NS', 'TXT', 'SRV', 'CAA', 'PTR', 'SOA']

function toDisplayName(full, zone) {
  const z = zoneFqdn(zone)
  const n = (full || '').toLowerCase()
  if (!z) return full || ''
  if (n === z) return '@'
  if (n.endsWith(`.${z}`)) return full.slice(0, full.length - z.length - 1)
  return full
}

const namePreview = computed(() => {
  const zone = zoneFqdn(props.zoneName)
  if (!name.value || name.value.trim() === '' || name.value.trim() === '@') {
    return zone || '—'
  }
  return resolveRecordName(name.value, zone)
})

const contentHint = computed(() => {
  switch (type.value) {
    case 'A':
      return t('misc.ipv4_address_e_g_192_0_2_10')
    case 'AAAA':
      return t('misc.ipv6_address_e_g_2001_db8_1')
    case 'CNAME':
    case 'NS':
      return t('misc.domain_name_with_a_trailing_dot_')
    case 'MX':
      return t('misc.priority_host_e_g_10_mail_exampl')
    case 'TXT':
      return t('misc.arbitrary_text_quotes_are_added_')
    case 'SRV':
      return t('misc.priority_weight_port_target_e_g_')
    case 'CAA':
      return t('misc2.m_flags_tag_value_e_g_0_issue_le')
    case 'SOA':
      return '«mname rname serial refresh retry expire minimum»'
    case 'PTR':
      return t('misc.domain_name_fqdn_the_ptr_record_')
    default:
      return ''
  }
})

const contentPlaceholder = computed(() => {
  switch (type.value) {
    case 'A':
      return '192.0.2.10'
    case 'AAAA':
      return '2001:db8::1'
    case 'CNAME':
      return 'target.example.org.'
    case 'MX':
      return '10 mail.example.org.'
    case 'TXT':
      return 'v=spf1 -all'
    case 'SRV':
      return '0 5 443 sip.example.org.'
    case 'CAA':
      return '0 issue "letsencrypt.org"'
    case 'SOA':
      return 'ns1.example.org. hostmaster.example.org. 1 10800 3600 604800 3600'
    case 'PTR':
      return 'hostname.example.org.'
    default:
      return ''
  }
})

watch(
  () => props.show,
  (val) => {
    if (val && props.record) {
      name.value = toDisplayName(props.record.name, props.zoneName)
      type.value = props.record.type
      ttl.value = props.record.ttl
      content.value = props.record.content
      disabled.value = props.record.disabled || false
    } else if (val) {
      name.value = '@'
      type.value = 'A'
      ttl.value = 3600
      content.value = ''
      disabled.value = false
    }
    errors.value = {}
    ptrIp.value = ''
  }
)

async function fillFromIp() {
  if (!ptrIp.value.trim()) return
  ptrLoading.value = true
  try {
    const data = await toolsApi.reverse(ptrIp.value.trim())
    if (data.ptr_name) {
      content.value = data.ptr_name
    } else {
      toast.push({ type: 'error', text: t('records.failedResolve') })
    }
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('records.reverseQueryError') })
  } finally {
    ptrLoading.value = false
  }
}

function handleSubmit() {
  const rec = {
    name: name.value,
    type: type.value,
    ttl: ttl.value,
    content: content.value
  }

  const { ok, errors: errs, normalized } = validateRecord(rec, {
    zoneName: props.zoneName,
    existingRecords: props.existingRecords,
    editing: props.editMode,
    original: props.editMode ? props.record : null
  })

  if (!ok) {
    errors.value = errs
    return
  }

  emit('submit', {
    name: normalized.name,
    type: normalized.type || type.value,
    ttl: normalized.ttl,
    content: normalized.content,
    disabled: disabled.value
  })
}
</script>

<template>
  <Modal :show="show" :title="editMode ? t('records.editRecord') : t('zones.addRecord')" @close="$emit('close')">
    <form @submit.prevent="handleSubmit" class="space-y-4">
      <div>
        <label class="mb-1 block text-sm font-medium">{{ t('tokens.name') }}</label>
        <input
          v-model="name"
          type="text"
          :placeholder="t('records.nameHint')"
          class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
        />
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('records.namePreview') }} <span class="font-mono">{{ namePreview }}</span>
        </p>
        <FieldError :message="errors.name" />
      </div>

      <div class="grid grid-cols-2 gap-4">
        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('zones.kind') }}</label>
          <select
            v-model="type"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          >
            <option v-for="t in recordTypes" :key="t" :value="t">{{ t }}</option>
          </select>
        </div>

        <div>
          <label class="mb-1 block text-sm font-medium">TTL</label>
          <input
            v-model.number="ttl"
            type="number"
            min="30"
            max="604800"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
          <FieldError :message="errors.ttl" />
        </div>
      </div>

      <div>
        <label class="mb-1 block text-sm font-medium">{{ t('monitor.value') }}</label>
        <input
          v-model="content"
          type="text"
          class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          :placeholder="contentPlaceholder"
        />
        <p v-if="contentHint" class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ contentHint }}</p>
        <FieldError :message="errors.content" />
      </div>

      <!-- PTR Helper -->
      <div v-if="type === 'PTR'" class="rounded-lg border border-blue-200 bg-blue-50 p-3 dark:border-blue-800 dark:bg-blue-900/20">
        <label class="mb-1 block text-sm font-medium">{{ t('records.fillFromIp') }}</label>
        <div class="flex gap-2">
          <input
            v-model="ptrIp"
            type="text"
            placeholder="192.0.2.10"
            class="flex-1 rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
          <button
            type="button"
            :disabled="ptrLoading || !ptrIp.trim()"
            class="rounded bg-blue-600 px-3 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
            @click="fillFromIp"
          >
            {{ ptrLoading ? '...' : t('records.fill') }}
          </button>
        </div>
      </div>

      <div v-if="editMode">
        <label class="flex items-center gap-2">
          <input v-model="disabled" type="checkbox" class="rounded" />
          <span class="text-sm">{{ t('records.disabled') }}</span>
        </label>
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
          class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700"
        >
          {{ editMode ? t('common.save') : t('common.add') }}
        </button>
      </div>
    </form>
  </Modal>
</template>
