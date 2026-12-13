<script setup>
import { ref, onMounted } from 'vue'
import { groupsApi, usersApi } from '../api/index.js'
import { useToastStore } from '../stores/toast.js'
import AppLayout from '../components/AppLayout.vue'
import Modal from '../components/Modal.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import ZonePermissionEditor from '../components/ZonePermissionEditor.vue'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const toast = useToastStore()

const groups = ref([])
const loading = ref(true)

const allUsers = ref([])

const showFormModal = ref(false)
const formLoading = ref(false)
const editingId = ref(null)
const formName = ref('')
const formDescription = ref('')
const formErrors = ref({})

const showMembersModal = ref(false)
const membersGroupId = ref(null)
const membersGroupName = ref('')
const memberUserIds = ref([])
const membersLoading = ref(false)

const showPermissionsModal = ref(false)
const permsGroupId = ref(null)
const permsGroupName = ref('')
const permsList = ref([])
const permsLoading = ref(false)

const showDeleteDialog = ref(false)
const deletingGroup = ref(null)
const deleting = ref(false)

async function fetchGroups() {
  loading.value = true
  try {
    groups.value = await groupsApi.list()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('groups.loadError') })
  } finally {
    loading.value = false
  }
}

async function fetchUsers() {
  try {
    allUsers.value = await usersApi.list()
  } catch {
    allUsers.value = []
  }
}

onMounted(() => {
  fetchGroups()
  fetchUsers()
})

function openCreate() {
  editingId.value = null
  formName.value = ''
  formDescription.value = ''
  formErrors.value = {}
  showFormModal.value = true
}

function openEdit(group) {
  editingId.value = group.id
  formName.value = group.name
  formDescription.value = group.description || ''
  formErrors.value = {}
  showFormModal.value = true
}

function validateForm() {
  formErrors.value = {}
  if (!formName.value.trim()) formErrors.value.name = t('tokens.nameRequired')
  return Object.keys(formErrors.value).length === 0
}

async function handleSave() {
  if (!validateForm()) return
  formLoading.value = true
  try {
    const body = {
      name: formName.value.trim(),
      description: formDescription.value.trim()
    }
    if (editingId.value) {
      await groupsApi.update(editingId.value, body)
      toast.push({ type: 'success', text: t('groups.updated') })
    } else {
      await groupsApi.create(body)
      toast.push({ type: 'success', text: t('groups.created') })
    }
    showFormModal.value = false
    await fetchGroups()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('records.saveError') })
  } finally {
    formLoading.value = false
  }
}

function openMembers(group) {
  membersGroupId.value = group.id
  membersGroupName.value = group.name
  memberUserIds.value = (group.members || []).map((m) => m.id)
  showMembersModal.value = true
}

function toggleMember(userId) {
  const idx = memberUserIds.value.indexOf(userId)
  if (idx >= 0) {
    memberUserIds.value.splice(idx, 1)
  } else {
    memberUserIds.value.push(userId)
  }
}

async function handleSaveMembers() {
  membersLoading.value = true
  try {
    await groupsApi.putMembers(membersGroupId.value, memberUserIds.value)
    toast.push({ type: 'success', text: t('groups.membersUpdated') })
    showMembersModal.value = false
    await fetchGroups()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('groups.membersUpdateError') })
  } finally {
    membersLoading.value = false
  }
}

function openPermissions(group) {
  permsGroupId.value = group.id
  permsGroupName.value = group.name
  permsList.value = (group.permissions || []).map((p) => ({ ...p }))
  showPermissionsModal.value = true
}

async function handleSavePermissions() {
  permsLoading.value = true
  try {
    await groupsApi.putPermissions(permsGroupId.value, permsList.value)
    toast.push({ type: 'success', text: t('groups.permsUpdated') })
    showPermissionsModal.value = false
    await fetchGroups()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('groups.permsUpdateError') })
  } finally {
    permsLoading.value = false
  }
}

function openDelete(group) {
  deletingGroup.value = group
  showDeleteDialog.value = true
}

async function handleDelete() {
  if (!deletingGroup.value) return
  deleting.value = true
  try {
    await groupsApi.remove(deletingGroup.value.id)
    toast.push({ type: 'success', text: t('groups.deleted') })
    showDeleteDialog.value = false
    await fetchGroups()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('records.deleteError') })
  } finally {
    deleting.value = false
  }
}
</script>

<template>
  <AppLayout>
    <div class="space-y-4">
      <div class="flex items-center justify-between">
        <h1 class="text-2xl font-bold">{{ t('nav.groups') }}</h1>
        <button
          class="rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700"
          @click="openCreate"
        >
          {{ t('groups.create') }}
        </button>
      </div>

      <div v-if="loading">
        <LoadingSkeleton :rows="3" :cols="4" />
      </div>

      <div v-else-if="groups.length === 0" class="rounded-lg border border-dashed border-gray-300 p-8 text-center text-gray-500 dark:border-gray-600">
        {{ t('groups.noGroups') }}
      </div>

      <div v-else class="rounded-lg border border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800">
        <div class="overflow-x-auto">
          <table class="w-full text-left text-sm">
            <thead>
              <tr class="border-b border-gray-200 dark:border-gray-700">
                <th class="px-4 py-3 font-medium">{{ t('tokens.name') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('groups.description') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('groups.members') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('users.permissions') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('common.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="group in groups"
                :key="group.id"
                class="border-b border-gray-100 dark:border-gray-800"
              >
                <td class="px-4 py-2 font-medium">{{ group.name }}</td>
                <td class="px-4 py-2 text-sm text-gray-600 dark:text-gray-400">{{ group.description || '-' }}</td>
                <td class="px-4 py-2 text-sm">{{ (group.members || []).length }}</td>
                <td class="px-4 py-2 text-sm">{{ (group.permissions || []).length }}</td>
                <td class="px-4 py-2">
                  <div class="flex gap-1">
                    <button
                      class="rounded px-2 py-1 text-sm text-blue-600 hover:bg-blue-50 dark:text-blue-400 dark:hover:bg-blue-900/30"
                      @click="openEdit(group)"
                    >
                      {{ t('common.edit') }}
                    </button>
                    <button
                      class="rounded px-2 py-1 text-sm text-blue-600 hover:bg-blue-50 dark:text-blue-400 dark:hover:bg-blue-900/30"
                      @click="openMembers(group)"
                    >
                      {{ t('groups.members') }}
                    </button>
                    <button
                      class="rounded px-2 py-1 text-sm text-blue-600 hover:bg-blue-50 dark:text-blue-400 dark:hover:bg-blue-900/30"
                      @click="openPermissions(group)"
                    >
                      {{ t('users.permissions') }}
                    </button>
                    <button
                      class="rounded px-2 py-1 text-sm text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-900/30"
                      @click="openDelete(group)"
                    >
                      {{ t('common.delete') }}
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <!-- Create / Edit Modal -->
    <Modal :show="showFormModal" :title="editingId ? t('groups.editTitle') : t('groups.create')" @close="showFormModal = false">
      <form @submit.prevent="handleSave" class="space-y-4">
        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('tokens.name') }}</label>
          <input
            v-model="formName"
            type="text"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
          <p v-if="formErrors.name" class="mt-1 text-sm text-red-600">{{ formErrors.name }}</p>
        </div>
        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('groups.description') }}</label>
          <input
            v-model="formDescription"
            type="text"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <button
            type="button"
            class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700"
            @click="showFormModal = false"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            type="submit"
            :disabled="formLoading"
            class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
          >
            {{ formLoading ? t('common.saving') : t('common.save') }}
          </button>
        </div>
      </form>
    </Modal>

    <!-- Members Modal -->
    <Modal :show="showMembersModal" :title="t('groups.membersTitle', { name: membersGroupName })" max-width="max-w-xl" @close="showMembersModal = false">
      <div class="space-y-4">
        <div v-if="allUsers.length === 0" class="text-sm text-gray-500 dark:text-gray-400">
          {{ t('groups.noUsers') }}
        </div>
        <div v-else class="max-h-80 space-y-1 overflow-y-auto">
          <label
            v-for="u in allUsers"
            :key="u.id"
            class="flex items-center gap-3 rounded p-2 hover:bg-gray-50 dark:hover:bg-gray-700/50"
          >
            <input
              type="checkbox"
              :checked="memberUserIds.includes(u.id)"
              class="h-4 w-4 rounded border-gray-300 text-blue-600"
              @change="toggleMember(u.id)"
            />
            <span class="text-sm">{{ u.username }}</span>
            <span v-if="u.role === 'admin'" class="text-xs text-gray-500 dark:text-gray-400">{{ t('misc2.m_admin') }}</span>
          </label>
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <button
            class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700"
            @click="showMembersModal = false"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            :disabled="membersLoading"
            class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
            @click="handleSaveMembers"
          >
            {{ membersLoading ? t('common.saving') : t('common.save') }}
          </button>
        </div>
      </div>
    </Modal>

    <!-- Permissions Modal -->
    <Modal :show="showPermissionsModal" :title="t('groups.permsTitle', { name: permsGroupName })" max-width="max-w-xl" @close="showPermissionsModal = false">
      <div class="space-y-4">
        <ZonePermissionEditor v-model="permsList" />
        <div class="flex justify-end gap-2 pt-2">
          <button
            class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700"
            @click="showPermissionsModal = false"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            :disabled="permsLoading"
            class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
            @click="handleSavePermissions"
          >
            {{ permsLoading ? t('common.saving') : t('common.save') }}
          </button>
        </div>
      </div>
    </Modal>

    <ConfirmDialog
      :show="showDeleteDialog"
      :title="t('groups.deleteConfirm')"
      :message="t('groups.deleteMessage', { name: deletingGroup?.name })"
      :confirm-text="t('common.delete')"
      :loading="deleting"
      @confirm="handleDelete"
      @cancel="showDeleteDialog = false"
    />
  </AppLayout>
</template>
