<script setup>
import { ref, onMounted } from 'vue'
import { usersApi, userPermissionsApi } from '../api/index.js'
import { useAuthStore } from '../stores/auth.js'
import { useToastStore } from '../stores/toast.js'
import AppLayout from '../components/AppLayout.vue'
import Modal from '../components/Modal.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import LoadingSkeleton from '../components/LoadingSkeleton.vue'
import ZonePermissionEditor from '../components/ZonePermissionEditor.vue'
import { useI18n } from '../i18n/index.js'
const { t } = useI18n()

const auth = useAuthStore()
const toast = useToastStore()

const users = ref([])
const loading = ref(true)

const showCreateModal = ref(false)
const createUsername = ref('')
const createPassword = ref('')
const createRole = ref('user')
const createEmail = ref('')
const createLoading = ref(false)
const createErrors = ref({})

const showDeleteDialog = ref(false)
const deletingUser = ref(null)
const deleting = ref(false)

const showResetDialog = ref(false)
const resettingUser = ref(null)
const newPassword = ref('')
const resetting = ref(false)

const editingUserId = ref(null)
const editingRole = ref('')

const showPermsModal = ref(false)
const permsUserId = ref(null)
const permsUserName = ref('')
const showEmailModal = ref(false)
const emailUser = ref(null)
const emailValue = ref('')
const emailSaving = ref(false)
const permsList = ref([])
const permsEffective = ref([])
const permsLoading = ref(false)
const permsSaving = ref(false)

function generatePassword(len = 12) {
  const chars = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789!@#$%^&*'
  let result = ''
  for (let i = 0; i < len; i++) {
    result += chars.charAt(Math.floor(Math.random() * chars.length))
  }
  return result
}

async function fetchUsers() {
  loading.value = true
  try {
    users.value = await usersApi.list()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('users.loadError') })
  } finally {
    loading.value = false
  }
}

onMounted(fetchUsers)

function openCreate() {
  createUsername.value = ''
  createPassword.value = ''
  createRole.value = 'user'
  createEmail.value = ''
  createErrors.value = {}
  showCreateModal.value = true
}

function validateCreate() {
  createErrors.value = {}
  if (!createUsername.value || createUsername.value.length < 3) {
    createErrors.value.username = t('users.usernameMin')
  }
  if (!createPassword.value || createPassword.value.length < 8) {
    createErrors.value.password = t('users.passwordMin')
  }
  return Object.keys(createErrors.value).length === 0
}

async function handleCreate() {
  if (!validateCreate()) return
  createLoading.value = true
  try {
    await usersApi.create({
      username: createUsername.value,
      password: createPassword.value,
      role: createRole.value,
      email: createEmail.value.trim() || undefined
    })
    toast.push({ type: 'success', text: t('users.created') })
    showCreateModal.value = false
    await fetchUsers()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('users.createError') })
  } finally {
    createLoading.value = false
  }
}

function openEmail(user) {
  emailUser.value = user
  emailValue.value = user.email || ''
  showEmailModal.value = true
}

async function saveEmail() {
  emailSaving.value = true
  try {
    await usersApi.update(emailUser.value.id, { email: emailValue.value.trim() })
    toast.push({ type: 'success', text: t('users.emailSaved') })
    showEmailModal.value = false
    await fetchUsers()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('users.updateError') })
  } finally {
    emailSaving.value = false
  }
}

async function toggleActive(user) {
  try {
    await usersApi.update(user.id, { is_active: !user.is_active })
    user.is_active = !user.is_active
    toast.push({
      type: 'success',
      text: user.username + ' — ' + (user.is_active ? t('users.activated') : t('users.deactivated'))
    })
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('users.updateError') })
  }
}

async function changeRole(user, newRole) {
  try {
    await usersApi.update(user.id, { role: newRole })
    user.role = newRole
    toast.push({ type: 'success', text: t('users.roleUpdated') })
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('users.updateError') })
  }
}

function openReset(user) {
  resettingUser.value = user
  newPassword.value = generatePassword()
  showResetDialog.value = true
}

async function handleReset() {
  if (!resettingUser.value) return
  resetting.value = true
  try {
    await usersApi.update(resettingUser.value.id, { password: newPassword.value })
    toast.push({ type: 'success', text: t('users.passwordReset') })
    showResetDialog.value = false
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('users.resetError') })
  } finally {
    resetting.value = false
  }
}

function copyPassword() {
  navigator.clipboard.writeText(newPassword.value)
}

function openDelete(user) {
  deletingUser.value = user
  showDeleteDialog.value = true
}

async function handleDelete() {
  if (!deletingUser.value) return
  deleting.value = true
  try {
    await usersApi.remove(deletingUser.value.id)
    toast.push({ type: 'success', text: t('users.deleted') })
    showDeleteDialog.value = false
    await fetchUsers()
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('records.deleteError') })
  } finally {
    deleting.value = false
  }
}

async function openPermissions(user) {
  permsUserId.value = user.id
  permsUserName.value = user.username
  permsList.value = []
  permsEffective.value = []
  showPermsModal.value = true
  permsLoading.value = true
  try {
    const data = await userPermissionsApi.get(user.id)
    permsList.value = (data.permissions || []).map((p) => ({ ...p }))
    permsEffective.value = data.effective || []
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('users.loadPermsError') })
  } finally {
    permsLoading.value = false
  }
}

async function handleSavePermissions() {
  permsSaving.value = true
  try {
    await userPermissionsApi.put(permsUserId.value, permsList.value)
    toast.push({ type: 'success', text: t('groups.permsUpdated') })
    showPermsModal.value = false
  } catch (e) {
    toast.push({ type: 'error', text: e.response?.data?.error || t('users.savePermsError') })
  } finally {
    permsSaving.value = false
  }
}
</script>

<template>
  <AppLayout>
    <div class="space-y-4">
      <div class="flex items-center justify-between">
        <h1 class="text-2xl font-bold">{{ t('nav.users') }}</h1>
        <button
          class="rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700"
          @click="openCreate"
        >
          {{ t('users.create') }}
        </button>
      </div>

      <div v-if="loading">
        <LoadingSkeleton :rows="5" :cols="5" />
      </div>

      <div v-else class="rounded-lg border border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800">
        <div class="overflow-x-auto">
          <table class="w-full text-left text-sm">
            <thead>
              <tr class="border-b border-gray-200 dark:border-gray-700">
                <th class="px-4 py-3 font-medium">{{ t('users.login') }}</th>
              <th class="px-4 py-3 font-medium">E-mail</th>
                <th class="px-4 py-3 font-medium">{{ t('common.role') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('dnssec.active') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('users.createdAt') }}</th>
                <th class="px-4 py-3 font-medium">{{ t('common.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="users.length === 0">
                <td colspan="5" class="px-4 py-8 text-center text-gray-500">{{ t('users.noUsers') }}</td>
              </tr>
              <tr
                v-for="user in users"
                :key="user.id"
                class="border-b border-gray-100 dark:border-gray-800"
              >
                <td class="px-4 py-2">
                  <div class="flex items-center gap-2">
                    <span class="font-medium">{{ user.username }}</span>
                    <span
                      v-if="user.must_change_password"
                      class="rounded bg-yellow-100 px-1.5 py-0.5 text-xs text-yellow-800 dark:bg-yellow-900/30 dark:text-yellow-400"
                    >
                      {{ t('users.changePassword') }}
                    </span>
                  </div>
                </td>
                <td class="px-4 py-2">
                  <select
                    :value="user.role"
                    :disabled="user.id === auth.user?.id"
                    class="rounded border border-gray-300 px-2 py-1 text-sm dark:border-gray-600 dark:bg-gray-700"
                    @change="changeRole(user, $event.target.value)"
                  >
                    <option value="admin">{{ t('common.admin') }}</option>
                    <option value="user">{{ t('common.user') }}</option>
                  </select>
                </td>
                <td class="px-4 py-2">
                  <button
                    :disabled="user.id === auth.user?.id"
                    class="relative inline-flex h-5 w-9 items-center rounded-full transition-colors disabled:opacity-50"
                    :class="user.is_active ? 'bg-blue-600' : 'bg-gray-300 dark:bg-gray-600'"
                    @click="toggleActive(user)"
                  >
                    <span
                      class="inline-block h-3 w-3 transform rounded-full bg-white transition-transform"
                      :class="user.is_active ? 'translate-x-5' : 'translate-x-1'"
                    />
                  </button>
                </td>
                <td class="px-4 py-2 text-sm">{{ user.email || '—' }}</td>
                <td class="px-4 py-2 text-sm">{{ new Date(user.created_at).toLocaleDateString('ru-RU') }}</td>
                <td class="px-4 py-2">
                  <div class="flex gap-1" v-if="user.id !== auth.user?.id">
                    <button
                      class="rounded px-2 py-1 text-sm text-blue-600 hover:bg-blue-50 dark:text-blue-400 dark:hover:bg-blue-900/30"
                      :title="t('users.permZoneRights')"
                      @click="openPermissions(user)"
                    >
                      {{ t('users.permissions') }}
                    </button>
                    <button
                      class="rounded px-2 py-1 text-sm text-blue-600 hover:bg-blue-50 dark:text-blue-400 dark:hover:bg-blue-900/30"
                      :title="t('profile.emailNotifications')"
                      @click="openEmail(user)"
                    >
                      E-mail
                    </button>
                    <button
                      class="rounded px-2 py-1 text-sm text-blue-600 hover:bg-blue-50 dark:text-blue-400 dark:hover:bg-blue-900/30"
                      @click="openReset(user)"
                    >
                      {{ t('users.resetPassword') }}
                    </button>
                    <button
                      class="rounded px-2 py-1 text-sm text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-900/30"
                      @click="openDelete(user)"
                    >
                      {{ t('common.delete') }}
                    </button>
                  </div>
                  <span v-else class="text-xs text-gray-400">{{ t('users.you') }}</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <!-- Create User Modal -->
    <Modal :show="showCreateModal" :title="t('users.create')" @close="showCreateModal = false">
      <form @submit.prevent="handleCreate" class="space-y-4">
        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('login.username') }}</label>
          <input
            v-model="createUsername"
            type="text"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
          <p v-if="createErrors.username" class="mt-1 text-sm text-red-600">{{ createErrors.username }}</p>
        </div>
        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('login.password') }}</label>
          <input
            v-model="createPassword"
            type="text"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
          <p v-if="createErrors.password" class="mt-1 text-sm text-red-600">{{ createErrors.password }}</p>
        </div>
        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('common.role') }}</label>
          <select
            v-model="createRole"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          >
            <option value="admin">{{ t('common.admin') }}</option>
            <option value="user">{{ t('common.user') }}</option>
          </select>
        </div>
        <div>
          <label class="mb-1 block text-sm font-medium">{{ t('users.email') }}</label>
          <input
            v-model="createEmail"
            type="email"
            placeholder="user@example.org"
            class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
          />
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('users.emailHint') }}
          </p>
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <button
            type="button"
            class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700"
            @click="showCreateModal = false"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            type="submit"
            :disabled="createLoading"
            class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
          >
            {{ createLoading ? t('common.creating') : t('common.create') }}
          </button>
        </div>
      </form>
    </Modal>

    <!-- Reset Password Dialog -->
    <ConfirmDialog
      :show="showResetDialog"
      :title="t('users.resetPassword')"
      :message="t('users.newPasswordLabel')"
      :confirm-text="t('common.save')"
      :loading="resetting"
      @confirm="handleReset"
      @cancel="showResetDialog = false"
    >
      <div class="mb-4">
        <div class="flex gap-2">
          <code class="flex-1 rounded bg-gray-100 px-3 py-2 text-sm dark:bg-gray-700">{{ newPassword }}</code>
          <button
            class="rounded bg-gray-200 px-3 py-2 text-sm hover:bg-gray-300 dark:bg-gray-600 dark:hover:bg-gray-500"
            @click="copyPassword"
          >
            {{ t('common.copy') }}
          </button>
        </div>
        <p class="mt-2 text-xs text-yellow-600 dark:text-yellow-400">
          {{ t('users.mustChangeHint') }}
        </p>
      </div>
    </ConfirmDialog>

    <!-- Delete User Dialog -->
    <ConfirmDialog
      :show="showDeleteDialog"
      :title="t('users.deleteConfirm')"
      :message="t('users.deleteMessage', { username: deletingUser?.username })"
      :confirm-text="t('common.delete')"
      :loading="deleting"
      @confirm="handleDelete"
      @cancel="showDeleteDialog = false"
    />

    <!-- Permissions Modal -->
    <Modal :show="showPermsModal" :title="t('misc2.m_zone_permissions_user', { user: permsUserName })" max-width="max-w-xl" @close="showPermsModal = false">
      <div class="space-y-4">
        <div v-if="permsLoading" class="text-sm text-gray-500 dark:text-gray-400">{{ t('common.loading') }}</div>
        <template v-else>
          <div>
            <label class="mb-2 block text-sm font-medium">{{ t('users.personalPerms') }}</label>
            <ZonePermissionEditor v-model="permsList" />
          </div>
          <div v-if="permsEffective.length > 0">
            <label class="mb-2 block text-sm font-medium">{{ t('users.effectivePerms') }}</label>
            <div class="rounded border border-gray-200 dark:border-gray-700">
              <table class="w-full text-left text-sm">
                <thead>
                  <tr class="border-b border-gray-200 dark:border-gray-700">
                    <th class="px-3 py-2 font-medium">{{ t('audit.zone') }}</th>
                    <th class="px-3 py-2 font-medium">{{ t('users.permRight') }}</th>
                    <th class="px-3 py-2 font-medium">{{ t('users.permSource') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr
                    v-for="(p, i) in permsEffective"
                    :key="i"
                    class="border-b border-gray-100 dark:border-gray-800"
                  >
                    <td class="px-3 py-2 text-sm font-mono">{{ p.zone }}</td>
                    <td class="px-3 py-2 text-sm">
                      <span
                        :class="[
                          'rounded px-1.5 py-0.5 text-xs font-medium',
                          p.permission === 'write'
                            ? 'bg-green-100 text-green-800 dark:bg-green-900/30 dark:text-green-400'
                            : 'bg-blue-100 text-blue-800 dark:bg-blue-900/30 dark:text-blue-400'
                        ]"
                      >
                        {{ p.permission === 'write' ? t('common.write') : t('common.read') }}
                      </span>
                    </td>
                    <td class="px-3 py-2 text-xs text-gray-500 dark:text-gray-400">{{ p.source }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
          <div class="flex justify-end gap-2 pt-2">
            <button
              class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700"
              @click="showPermsModal = false"
            >
              {{ t('common.cancel') }}
            </button>
            <button
              :disabled="permsSaving"
              class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
              @click="handleSavePermissions"
            >
              {{ permsSaving ? t('common.saving') : t('common.save') }}
            </button>
          </div>
        </template>
      </div>
    </Modal>
  </AppLayout>
  <Modal :show="showEmailModal" :title="t('users.emailTitle')" @close="showEmailModal = false">
    <form class="space-y-4" @submit.prevent="saveEmail">
      <div>
        <label class="mb-1 block text-sm font-medium">{{ t('users.emailFor', { username: emailUser?.username }) }}</label>
        <input
          v-model="emailValue"
          type="email"
          placeholder="user@example.org"
          class="w-full rounded border border-gray-300 px-3 py-2 text-sm dark:border-gray-600 dark:bg-gray-700 dark:text-gray-100"
        />
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('users.emailDisableHint') }}
        </p>
      </div>
      <div class="flex justify-end gap-2">
        <button type="button" class="rounded px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700" @click="showEmailModal = false">
          {{ t('common.cancel') }}
        </button>
        <button type="submit" :disabled="emailSaving" class="rounded bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50">
          {{ emailSaving ? t('common.saving') : t('common.save') }}
        </button>
      </div>
    </form>
  </Modal>
</template>
