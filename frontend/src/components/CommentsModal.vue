<script setup>
import { ref, watch } from 'vue'
import { commentsApi } from '../api/index.js'
import { useToastStore } from '../stores/toast.js'
import Modal from './Modal.vue'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const props = defineProps({
  show: { type: Boolean, default: false },
  zoneId: { type: String, default: '' },
  name: { type: String, default: '' },
  type: { type: String, default: '' },
  comments: { type: Array, default: () => [] }
})

const emit = defineEmits(['close', 'updated'])

const toast = useToastStore()

const list = ref([])
const newContent = ref('')
const newAccount = ref('')
const saving = ref(false)

watch(
  () => props.show,
  (val) => {
    if (val) {
      list.value = props.comments.map((c) => ({
        content: c.content,
        account: c.account || ''
      }))
      newContent.value = ''
      newAccount.value = ''
    }
  }
)

function addComment() {
  const text = newContent.value.trim()
  if (!text) return
  list.value.push({ content: text, account: newAccount.value.trim() })
  newContent.value = ''
  newAccount.value = ''
}

function removeComment(idx) {
  list.value.splice(idx, 1)
}

function editComment(idx, field, value) {
  list.value[idx][field] = value
}

async function handleSave() {
  if (list.value.some((c) => !c.content.trim())) {
    toast.push({ type: 'error', text: t('comments.emptyError') })
    return
  }
  saving.value = true
  try {
    const payload = list.value.map((c) => ({
      content: c.content.trim(),
      ...(c.account ? { account: c.account.trim() } : {})
    }))
    await commentsApi.replace(props.zoneId, props.name, props.type, payload)
    toast.push({ type: 'success', text: t('comments.saved') })
    emit('updated')
    emit('close')
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('comments.saveError') })
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <Modal :show="show" :title="t('comments.title')" max-width="max-w-xl" @close="$emit('close')">
    <div class="space-y-4">
      <div class="rounded bg-gray-50 px-3 py-2 text-sm dark:bg-gray-700/50">
        <span class="font-medium">{{ name }}</span>
        <span class="ml-1 rounded bg-gray-200 px-1.5 py-0.5 text-xs dark:bg-gray-600">{{ type }}</span>
      </div>

      <div v-if="list.length === 0" class="py-4 text-center text-sm text-gray-500 dark:text-gray-400">
        {{ t('comments.noComments') }}
      </div>

      <div v-for="(c, idx) in list" :key="idx" class="rounded border border-gray-200 p-3 dark:border-gray-600">
        <div class="mb-2 flex items-start justify-between gap-2">
          <textarea
            :value="c.content"
            rows="2"
            class="flex-1 rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
            @input="editComment(idx, 'content', $event.target.value)"
          />
          <button
            class="mt-1 shrink-0 rounded p-1 text-red-500 hover:bg-red-50 dark:hover:bg-red-900/30"
            :title="t('common.delete')"
            @click="removeComment(idx)"
          >
            <svg class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12" />
            </svg>
          </button>
        </div>
        <input
          :value="c.account"
          type="text"
          :placeholder="t('comments.author')"
          class="w-full rounded border border-gray-300 px-3 py-1.5 text-xs dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          @input="editComment(idx, 'account', $event.target.value)"
        />
      </div>

      <div class="border-t border-gray-200 pt-4 dark:border-gray-600">
        <div class="mb-2 text-sm font-medium">{{ t('records.addComment') }}</div>
        <textarea
          v-model="newContent"
          rows="2"
          :placeholder="t('comments.text')"
          class="mb-2 w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
        />
        <div class="flex items-center gap-2">
          <input
            v-model="newAccount"
            type="text"
            :placeholder="t('comments.author')"
            class="flex-1 rounded border border-gray-300 px-3 py-1.5 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
          <button
            :disabled="!newContent.trim()"
            class="rounded bg-gray-200 px-3 py-1.5 text-sm hover:bg-gray-300 disabled:opacity-50 dark:bg-gray-600 dark:hover:bg-gray-500"
            @click="addComment"
          >
            {{ t('common.add') }}
          </button>
        </div>
      </div>

      <div class="flex justify-end gap-2">
        <button
          class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700"
          @click="$emit('close')"
        >
          {{ t('common.close') }}
        </button>
        <button
          :disabled="saving"
          class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
          @click="handleSave"
        >
          {{ saving ? t('common.saving') : t('common.save') }}
        </button>
      </div>
    </div>
  </Modal>
</template>
