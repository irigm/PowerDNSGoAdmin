<script setup>
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

defineProps({
  show: { type: Boolean, default: false },
  title: { type: String, default: '' },
  message: { type: String, default: '' },
  confirmText: { type: String, default: '' },
  confirmInput: { type: String, default: '' },
  requireInput: { type: String, default: '' },
  loading: { type: Boolean, default: false }
})

defineEmits(['confirm', 'cancel'])

function onKeydown(e) {
  if (e.key === 'Enter') {
    e.preventDefault()
  }
}
</script>

<template>
  <Teleport to="body">
    <div
      v-if="show"
      class="fixed inset-0 z-50 flex items-center justify-center p-4"
      @click.self="$emit('cancel')"
    >
      <div class="fixed inset-0 bg-black/50" @click="$emit('cancel')" />
      <div
        class="relative z-10 w-full max-w-md rounded-lg bg-white p-6 shadow-xl dark:bg-gray-800"
        @keydown="onKeydown"
      >
        <h3 class="mb-2 text-lg font-semibold">{{ title }}</h3>
        <p class="mb-4 text-sm text-gray-600 dark:text-gray-300">{{ message }}</p>
        <slot />
        <div v-if="requireInput" class="mb-4">
          <input
            type="text"
            :placeholder="requireInput"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
            :value="confirmInput"
            @input="$emit('update:confirmInput', $event.target.value)"
          />
        </div>
        <div class="flex justify-end gap-2">
          <button
            class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700"
            @click="$emit('cancel')"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            :disabled="loading || (!!requireInput && confirmInput !== requireInput)"
            class="rounded bg-red-600 px-4 py-2 text-sm text-white hover:bg-red-700 disabled:opacity-50 disabled:cursor-not-allowed"
            @click="$emit('confirm')"
          >
            {{ loading ? t('common.deleting') : confirmText }}
          </button>
        </div>
      </div>
    </div>
  </Teleport>
</template>
