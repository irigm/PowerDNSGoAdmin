<script setup>
import { ref, onMounted, watch } from 'vue'
import { zonesApi } from '../api/index.js'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const props = defineProps({
  modelValue: { type: Array, default: () => [] }
})

const emit = defineEmits(['update:modelValue'])

const zoneList = ref([])

onMounted(async () => {
  try {
    const data = await zonesApi.list()
    zoneList.value = (data || []).map((z) => z.name || z.id)
  } catch {
    zoneList.value = []
  }
})

function addItem() {
  const items = [...props.modelValue, { zone: '', permission: 'read' }]
  emit('update:modelValue', items)
}

function removeItem(index) {
  const items = props.modelValue.filter((_, i) => i !== index)
  emit('update:modelValue', items)
}

function updateField(index, field, value) {
  const items = props.modelValue.map((item, i) => {
    if (i === index) return { ...item, [field]: value }
    return item
  })
  emit('update:modelValue', items)
}
</script>

<template>
  <div class="space-y-2">
    <div v-if="modelValue.length === 0" class="py-2 text-sm text-gray-500 dark:text-gray-400">
      {{ t('permissions.notSet') }}
    </div>
    <div
      v-for="(item, i) in modelValue"
      :key="i"
      class="flex items-center gap-2"
    >
      <div class="flex-1">
        <input
          :value="item.zone"
          list="zone-perm-datalist"
          type="text"
          :placeholder="t('misc.example_org_or')"
          class="w-full rounded border border-gray-300 px-3 py-1.5 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          @input="updateField(i, 'zone', $event.target.value)"
        />
      </div>
      <select
        :value="item.permission"
        class="rounded border border-gray-300 px-2 py-1.5 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
        @change="updateField(i, 'permission', $event.target.value)"
      >
        <option value="read">{{ t('common.read') }}</option>
        <option value="write">{{ t('common.write') }}</option>
      </select>
      <button
        type="button"
        class="shrink-0 rounded px-2 py-1 text-sm text-red-500 hover:bg-red-50 dark:hover:bg-red-900/30"
        @click="removeItem(i)"
      >
        &times;
      </button>
    </div>

    <datalist id="zone-perm-datalist">
      <option value="*">{{ t('permissions.allZones') }}</option>
      <option v-for="z in zoneList" :key="z" :value="z" />
    </datalist>

    <button
      type="button"
      class="text-sm text-blue-600 hover:underline dark:text-blue-400"
      @click="addItem"
    >
      {{ t('permissions.addPerm') }}
    </button>
  </div>
</template>
