import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '../stores/auth.js'

import LoginView from '../views/LoginView.vue'
import DashboardView from '../views/DashboardView.vue'
import ZoneDetailView from '../views/ZoneDetailView.vue'
import AuditLogView from '../views/AuditLogView.vue'
import UsersView from '../views/UsersView.vue'
import ProfileView from '../views/ProfileView.vue'
import MonitorView from '../views/MonitorView.vue'
import TemplatesView from '../views/TemplatesView.vue'
import TsigKeysView from '../views/TsigKeysView.vue'
import SupermastersView from '../views/SupermastersView.vue'
import GroupsView from '../views/GroupsView.vue'
import DyndnsTokensView from '../views/DyndnsTokensView.vue'
import ApiTokensView from '../views/ApiTokensView.vue'

const routes = [
  {
    path: '/login',
    name: 'login',
    component: LoginView,
    meta: { guest: true }
  },
  {
    path: '/',
    name: 'dashboard',
    component: DashboardView
  },
  {
    path: '/zones/:zoneId',
    name: 'zoneDetail',
    component: ZoneDetailView,
    props: true
  },
  {
    path: '/audit',
    name: 'audit',
    component: AuditLogView
  },
  {
    path: '/users',
    name: 'users',
    component: UsersView,
    meta: { requiresAdmin: true }
  },
  {
    path: '/groups',
    name: 'groups',
    component: GroupsView,
    meta: { requiresAdmin: true }
  },
  {
    path: '/dyndns',
    name: 'dyndns',
    component: DyndnsTokensView
  },
  {
    path: '/tokens',
    name: 'tokens',
    component: ApiTokensView
  },
  {
    path: '/profile',
    name: 'profile',
    component: ProfileView
  },
  {
    path: '/monitor',
    name: 'monitor',
    component: MonitorView
  },
  {
    path: '/templates',
    name: 'templates',
    component: TemplatesView,
    meta: { requiresAdmin: true }
  },
  {
    path: '/tsigkeys',
    name: 'tsigkeys',
    component: TsigKeysView,
    meta: { requiresAdmin: true }
  },
  {
    path: '/supermasters',
    name: 'supermasters',
    component: SupermastersView,
    meta: { requiresAdmin: true }
  },
  {
    path: '/:pathMatch(.*)*',
    redirect: '/'
  }
]

const router = createRouter({
  history: createWebHistory(),
  routes
})

router.beforeEach(async (to) => {
  const auth = useAuthStore()

  if (!auth.initialized) {
    await auth.fetchMe()
  }

  if (auth.user && auth.user.must_change_password && to.name !== 'profile') {
    return { name: 'profile' }
  }

  if (!auth.isAuthenticated && !to.meta.guest) {
    return {
      name: 'login',
      query: { redirect: to.fullPath }
    }
  }

  if (to.meta.requiresAdmin && !auth.isAdmin) {
    return { name: 'dashboard' }
  }

  if (auth.isAuthenticated && to.meta.guest) {
    return { name: 'dashboard' }
  }
})

export default router
