<script setup>
import { ref, onMounted, onBeforeUnmount } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { useI18n } from '../i18n/index.js'
import { useAuthStore } from '../stores/auth.js'
import { useCapabilitiesStore } from '../stores/capabilities.js'
import { healthApi } from '../api/index.js'
import { useBuildInfo, formatBuildDate } from '../composables/useBuildInfo.js'
import { setLocale } from '../i18n/index.js'
import ThemeToggle from './ThemeToggle.vue'
import GlobalSearch from './GlobalSearch.vue'

const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const caps = useCapabilitiesStore()
const { buildInfo } = useBuildInfo()
const sidebarOpen = ref(false)

const pdnsStatus = ref({ ok: false, version: '', loading: true })
const pdnsBannerDismissed = ref(false)
let healthTimer = null

const roleBadge = {
  admin: () => t('common.admin'),
  user: () => t('common.user')
}

function isActive(path) {
  if (path === '/') return route.path === '/'
  return route.path.startsWith(path)
}

function switchLang(lang) {
  setLocale(lang)
}

async function checkPdns() {
  try {
    const data = await healthApi.checkPdns()
    pdnsStatus.value = { ok: true, version: data.version || '', loading: false }
    pdnsBannerDismissed.value = false
  } catch {
    pdnsStatus.value = { ok: false, version: '', loading: false }
  }
}

async function handleLogout() {
  await auth.logout()
  router.push({ path: '/login' })
}

onMounted(() => {
  checkPdns()
  healthTimer = setInterval(checkPdns, 30000)
})

onBeforeUnmount(() => {
  clearInterval(healthTimer)
})
</script>

<template>
  <div class="flex h-screen overflow-hidden">
    <div
      v-if="sidebarOpen"
      class="fixed inset-0 z-30 bg-black/50 lg:hidden"
      @click="sidebarOpen = false"
    />

    <aside
      :class="[
        'fixed z-40 flex h-full w-64 flex-col border-r border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800 transition-transform lg:translate-x-0',
        sidebarOpen ? 'translate-x-0' : '-translate-x-full'
      ]"
    >
      <div class="flex items-center gap-2 border-b border-gray-200 px-6 py-4 dark:border-gray-700">
        <svg class="h-6 w-6 text-blue-600" fill="none" viewBox="0 0 24 24" stroke="currentColor">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M20 7l-8-4-8 4m16 0l-8 4m8-4v10l-8 4m0-10L4 7m8 4v10M4 7v10l8 4" />
        </svg>
        <span class="text-lg font-bold">PowerDNS Admin</span>
      </div>

      <nav class="flex-1 overflow-y-auto px-3 py-4">
        <RouterLink
          to="/"
          class="flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors"
          :class="isActive('/') && !isActive('/zones') ? 'bg-blue-50 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700'"
          @click="sidebarOpen = false"
        >
          <svg class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M3 12l2-2m0 0l7-7 7 7M5 10v10a1 1 0 001 1h3m10-11l2 2m-2-2v10a1 1 0 01-1 1h-3m-6 0a1 1 0 001-1v-4a1 1 0 011-1h2a1 1 0 011 1v4a1 1 0 001 1m-6 0h6" />
          </svg>
          {{ t('nav.zones') }}
        </RouterLink>

        <RouterLink
          v-if="caps.enabled('statistics')"
          to="/monitor"
          class="flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors"
          :class="isActive('/monitor') ? 'bg-blue-50 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700'"
          @click="sidebarOpen = false"
        >
          <svg class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 19v-6a2 2 0 00-2-2H5a2 2 0 00-2 2v6a2 2 0 002 2h2a2 2 0 002-2zm0 0V9a2 2 0 012-2h2a2 2 0 012 2v10m-6 0a2 2 0 002 2h2a2 2 0 002-2m0 0V5a2 2 0 012-2h2a2 2 0 012 2v14a2 2 0 01-2 2h-2a2 2 0 01-2-2z" />
          </svg>
          {{ t('nav.monitor') }}
        </RouterLink>

        <RouterLink
          to="/audit"
          class="flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors"
          :class="isActive('/audit') ? 'bg-blue-50 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700'"
          @click="sidebarOpen = false"
        >
          <svg class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2M9 5a2 2 0 012-2h2a2 2 0 012 2" />
          </svg>
          {{ t('nav.audit') }}
        </RouterLink>

        <RouterLink
          v-if="auth.isAdmin && caps.enabled('tsig')"
          to="/tsigkeys"
          class="flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors"
          :class="isActive('/tsigkeys') ? 'bg-blue-50 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700'"
          @click="sidebarOpen = false"
        >
          <svg class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 7a2 2 0 012 2m4 0a6 6 0 01-7.743 5.743L11 17H9v2H7v2H4a1 1 0 01-1-1v-2.586a1 1 0 01.293-.707l5.964-5.964A6 6 0 1121 9z" />
          </svg>
          {{ t('nav.tsig') }}
        </RouterLink>

        <RouterLink
          v-if="auth.isAdmin && caps.enabled('supermasters')"
          to="/supermasters"
          class="flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors"
          :class="isActive('/supermasters') ? 'bg-blue-50 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700'"
          @click="sidebarOpen = false"
        >
          <svg class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 12h14M5 12a2 2 0 01-2-2V6a2 2 0 012-2h14a2 2 0 012 2v4a2 2 0 01-2 2M5 12a2 2 0 00-2 2v4a2 2 0 002 2h14a2 2 0 002-2v-4a2 2 0 00-2-2" />
          </svg>
          {{ t('nav.supermasters') }}
        </RouterLink>

        <RouterLink
          v-if="auth.isAdmin"
          to="/templates"
          class="flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors"
          :class="isActive('/templates') ? 'bg-blue-50 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700'"
          @click="sidebarOpen = false"
        >
          <svg class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 12h6m-6 4h6m2 5H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z" />
          </svg>
          {{ t('nav.templates') }}
        </RouterLink>

        <RouterLink
          v-if="auth.isAdmin"
          to="/groups"
          class="flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors"
          :class="isActive('/groups') ? 'bg-blue-50 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700'"
          @click="sidebarOpen = false"
        >
          <svg class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M17 20h5v-2a3 3 0 00-5.356-1.857M17 20H7m10 0v-2c0-.656-.126-1.283-.356-1.857M7 20H2v-2a3 3 0 015.356-1.857M7 20v-2c0-.656.126-1.283.356-1.857m0 0a5.002 5.002 0 019.288 0M15 7a3 3 0 11-6 0 3 3 0 016 0zm6 3a2 2 0 11-4 0 2 2 0 014 0zM7 10a2 2 0 11-4 0 2 2 0 014 0z" />
          </svg>
          {{ t('nav.groups') }}
        </RouterLink>

        <RouterLink
          v-if="auth.isAdmin"
          to="/users"
          class="flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors"
          :class="isActive('/users') ? 'bg-blue-50 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700'"
          @click="sidebarOpen = false"
        >
          <svg class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 4.354a4 4 0 110 5.292M15 21H3v-1a6 6 0 0112 0v1zm0 0h6v-1a6 6 0 00-9-5.197M13 7a4 4 0 11-8 0 4 4 0 018 0z" />
          </svg>
          {{ t('nav.users') }}
        </RouterLink>

        <RouterLink
          to="/dyndns"
          class="flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors"
          :class="isActive('/dyndns') ? 'bg-blue-50 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700'"
          @click="sidebarOpen = false"
        >
          <svg class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15" />
          </svg>
          {{ t('nav.dyndns') }}
        </RouterLink>

        <RouterLink
          to="/tokens"
          class="flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors"
          :class="isActive('/tokens') ? 'bg-blue-50 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700'"
          @click="sidebarOpen = false"
        >
          <svg class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 7a2 2 0 012 2m4 0a6 6 0 01-7.743 5.743L11 17H9v2H7v2H4a1 1 0 01-1-1v-2.586a1 1 0 01.293-.707l5.964-5.964A6 6 0 1121 9z" />
          </svg>
          {{ t('nav.tokens') }}
        </RouterLink>

        <RouterLink
          to="/profile"
          class="flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors"
          :class="isActive('/profile') ? 'bg-blue-50 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400' : 'text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700'"
          @click="sidebarOpen = false"
        >
          <svg class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M16 7a4 4 0 11-8 0 4 4 0 018 0zM12 14a7 7 0 00-7 7h14a7 7 0 00-7-7z" />
          </svg>
          {{ t('nav.profile') }}
        </RouterLink>
      </nav>

      <div class="border-t border-gray-200 px-4 py-3 text-xs leading-5 text-gray-500 dark:border-gray-700 dark:text-gray-400">
        <div class="truncate" :title="buildInfo.version ? `${t('misc.version')}: ${buildInfo.version}` : ''">
          {{ t('misc.version') }}: {{ buildInfo.version || '—' }}
        </div>
        <div
          v-if="formatBuildDate(buildInfo.buildDate)"
          class="truncate"
          :title="buildInfo.buildDate"
        >
          {{ t('misc.buildDate') }}: {{ formatBuildDate(buildInfo.buildDate) }}
        </div>
      </div>
    </aside>

    <div class="flex flex-1 flex-col lg:ml-64">
      <div
        v-if="!pdnsStatus.loading && !pdnsStatus.ok && !pdnsBannerDismissed"
        class="flex items-center justify-between bg-red-600 px-4 py-2 text-sm text-white"
      >
        <span>{{ t('nav.pdnsUnavailable') }}</span>
        <button class="rounded p-1 hover:bg-red-700" @click="pdnsBannerDismissed = true">
          <svg class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12" />
          </svg>
        </button>
      </div>

      <header class="flex items-center justify-between border-b border-gray-200 bg-white px-4 py-3 dark:border-gray-700 dark:bg-gray-800 lg:px-6">
        <button
          class="rounded-lg p-2 hover:bg-gray-100 dark:hover:bg-gray-700 lg:hidden"
          @click="sidebarOpen = !sidebarOpen"
        >
          <svg class="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 6h16M4 12h16M4 18h16" />
          </svg>
        </button>

        <div class="flex flex-1 items-center justify-end gap-3">
          <GlobalSearch />

          <div class="hidden items-center gap-1.5 text-xs text-gray-500 dark:text-gray-400 sm:flex">
            <span
              :class="[
                'inline-block h-2 w-2 rounded-full',
                pdnsStatus.loading ? 'bg-yellow-400 animate-pulse' : pdnsStatus.ok ? 'bg-green-500' : 'bg-red-500'
              ]"
            />
            <span v-if="pdnsStatus.ok">PDNS {{ pdnsStatus.version }}</span>
            <span v-else-if="!pdnsStatus.loading">PDNS offline</span>
          </div>

          <div class="flex items-center gap-1 rounded-lg border border-gray-200 dark:border-gray-600">
            <button
              class="rounded-l-lg px-2 py-1 text-xs font-medium transition-colors"
              :class="locale === 'ru' ? 'bg-blue-600 text-white' : 'text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700'"
              :title="t('misc.russian')"
              @click="switchLang('ru')"
            >RU</button>
            <button
              class="rounded-r-lg px-2 py-1 text-xs font-medium transition-colors"
              :class="locale === 'en' ? 'bg-blue-600 text-white' : 'text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700'"
              title="English"
              @click="switchLang('en')"
            >EN</button>
          </div>

          <div class="text-right">
            <div class="text-sm font-medium">{{ auth.user?.username }}</div>
            <div class="text-xs text-gray-500 dark:text-gray-400">
              {{ roleBadge[auth.user?.role]?.() || auth.user?.role }}
            </div>
          </div>

          <ThemeToggle />

          <button
            class="rounded-lg px-3 py-1.5 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-700"
            @click="handleLogout"
          >
            {{ t('nav.logout') }}
          </button>
        </div>
      </header>

      <main class="flex-1 overflow-y-auto p-4 lg:p-6">
        <slot />
      </main>
    </div>
  </div>
</template>
