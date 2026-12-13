import client from './client.js'

export const authApi = {
  login(username, password) {
    return client.post('/auth/login', { username, password }).then((r) => r.data)
  },
  refresh() {
    return client.post('/auth/refresh').then((r) => r.data)
  },
  logout() {
    return client.post('/auth/logout')
  },
  me() {
    return client.get('/auth/me').then((r) => r.data)
  },
  updateProfile(email) {
    return client.put('/auth/me', { email }).then((r) => r.data)
  },
  changePassword(currentPassword, newPassword) {
    return client.post('/auth/change-password', {
      current_password: currentPassword,
      new_password: newPassword
    })
  }
}

export const totpApi = {
  getStatus() {
    return client.get('/auth/totp').then((r) => r.data)
  },
  setup() {
    return client.post('/auth/totp/setup').then((r) => r.data)
  },
  confirm(code) {
    return client.post('/auth/totp/confirm', { code }).then((r) => r.data)
  },
  loginTotp(codeOrRecovery) {
    return client.post('/auth/totp', codeOrRecovery).then((r) => r.data)
  },
  remove(password) {
    return client.delete('/auth/totp', { data: { password } })
  }
}

export const sessionsApi = {
  list() {
    return client.get('/auth/sessions').then((r) => r.data)
  },
  remove(familyId) {
    return client.delete(`/auth/sessions/${encodeURIComponent(familyId)}`)
  },
  revokeOthers() {
    return client.post('/auth/sessions/revoke-others').then((r) => r.data)
  }
}

export const zonesApi = {
  list(search = '') {
    return client.get('/zones', { params: { search } }).then((r) => r.data)
  },
  create(data) {
    return client.post('/zones', data).then((r) => r.data)
  },
  get(zoneId) {
    return client.get(`/zones/${encodeURIComponent(zoneId)}`).then((r) => r.data)
  },
  update(zoneId, data) {
    return client.put(`/zones/${encodeURIComponent(zoneId)}`, data).then((r) => r.data)
  },
  remove(zoneId) {
    return client.delete(`/zones/${encodeURIComponent(zoneId)}`)
  }
}

export const zoneOpsApi = {
  notify(zoneId) {
    return client.post(`/zones/${encodeURIComponent(zoneId)}/notify`)
  },
  axfrRetrieve(zoneId, primary) {
    return client.post(`/zones/${encodeURIComponent(zoneId)}/axfr-retrieve`, primary ? { primary } : {})
  },
  rectify(zoneId) {
    return client.post(`/zones/${encodeURIComponent(zoneId)}/rectify`)
  },
  async exportZone(zoneId) {
    const res = await client.get(`/zones/${encodeURIComponent(zoneId)}/export`, { responseType: 'text' })
    const disposition = res.headers['content-disposition'] || ''
    const match = disposition.match(/filename="?([^";\n]+)"?/)
    const filename = match ? match[1] : `${zoneId}zone.txt`
    const blob = new Blob([res.data], { type: 'text/plain' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = filename
    document.body.appendChild(a)
    a.click()
    document.body.removeChild(a)
    URL.revokeObjectURL(url)
    return res.data
  },
  importZone(data) {
    return client.post('/zones/import', data).then((r) => r.data)
  },
  bulkCreate(data) {
    return client.post('/zones/bulk', data).then((r) => r.data)
  },
  applyTemplate(zoneId, templateId) {
    return client.post(`/zones/${encodeURIComponent(zoneId)}/apply-template`, { template_id: templateId, mode: 'merge' }).then((r) => r.data)
  }
}

export const recordsApi = {
  add(zoneId, record) {
    return client
      .post(`/zones/${encodeURIComponent(zoneId)}/records`, record)
      .then((r) => r.data)
  },
  update(zoneId, oldRecord, newRecord) {
    return client
      .put(`/zones/${encodeURIComponent(zoneId)}/records`, {
        old: oldRecord,
        new: newRecord
      })
      .then((r) => r.data)
  },
  remove(zoneId, record) {
    return client.delete(`/zones/${encodeURIComponent(zoneId)}/records`, {
      data: record
    })
  },
  bulk(zoneId, data) {
    return client
      .post(`/zones/${encodeURIComponent(zoneId)}/records/bulk`, data)
      .then((r) => r.data)
  }
}

export const commentsApi = {
  replace(zoneId, name, type, comments) {
    return client
      .put(`/zones/${encodeURIComponent(zoneId)}/comments`, { name, type, comments })
      .then((r) => r.data)
  }
}

export const auditApi = {
  list(params = {}) {
    return client.get('/audit', { params }).then((r) => r.data)
  },
  actions() {
    return client.get('/audit/actions').then((r) => r.data)
  },
  rollback(id, force) {
    return client
      .post(`/audit/${encodeURIComponent(id)}/rollback`, force ? { force: true } : {})
      .then((r) => r.data)
  }
}

export const usersApi = {
  list() {
    return client.get('/users').then((r) => r.data)
  },
  create(data) {
    return client.post('/users', data).then((r) => r.data)
  },
  update(id, data) {
    return client.put(`/users/${id}`, data).then((r) => r.data)
  },
  remove(id) {
    return client.delete(`/users/${id}`)
  }
}

export const userPermissionsApi = {
  get(userId) {
    return client.get(`/users/${userId}/permissions`).then((r) => r.data)
  },
  put(userId, permissions) {
    return client.put(`/users/${userId}/permissions`, { permissions })
  }
}

export const healthApi = {
  check() {
    return client.get('/health').then((r) => r.data)
  },
  checkPdns() {
    return client.get('/health/pdns').then((r) => r.data)
  }
}

export const supermastersApi = {
  list() {
    return client.get('/supermasters').then((r) => r.data)
  },
  create(data) {
    return client.post('/supermasters', data).then((r) => r.data)
  },
  remove(ip, nameserver) {
    return client.delete(`/supermasters/${encodeURIComponent(ip)}/${encodeURIComponent(nameserver)}`)
  }
}

export const tsigApi = {
  list() {
    return client.get('/tsigkeys').then((r) => r.data)
  },
  create(data) {
    return client.post('/tsigkeys', data).then((r) => r.data)
  },
  update(id, data) {
    return client.put(`/tsigkeys/${encodeURIComponent(id)}`, data).then((r) => r.data)
  },
  remove(id) {
    return client.delete(`/tsigkeys/${encodeURIComponent(id)}`)
  }
}

export const metadataApi = {
  list(zoneId) {
    return client.get(`/zones/${encodeURIComponent(zoneId)}/metadata`).then((r) => r.data)
  },
  kinds(zoneId) {
    return client.get(`/zones/${encodeURIComponent(zoneId)}/metadata/kinds`).then((r) => r.data)
  },
  put(zoneId, kind, values) {
    return client.put(`/zones/${encodeURIComponent(zoneId)}/metadata/${encodeURIComponent(kind)}`, { values })
  },
  remove(zoneId, kind) {
    return client.delete(`/zones/${encodeURIComponent(zoneId)}/metadata/${encodeURIComponent(kind)}`)
  }
}

export const dnssecApi = {
  get(zoneId) {
    return client.get(`/zones/${encodeURIComponent(zoneId)}/dnssec`).then((r) => r.data)
  },
  createKey(zoneId, data) {
    return client.post(`/zones/${encodeURIComponent(zoneId)}/dnssec/keys`, data).then((r) => r.data)
  },
  updateKey(zoneId, keyId, data) {
    return client.put(`/zones/${encodeURIComponent(zoneId)}/dnssec/keys/${keyId}`, data).then((r) => r.data)
  },
  deleteKey(zoneId, keyId) {
    return client.delete(`/zones/${encodeURIComponent(zoneId)}/dnssec/keys/${keyId}`)
  }
}

export const serverApi = {
  info() {
    return client.get('/server').then((r) => r.data)
  },
  statistics(rings = false) {
    return client.get('/server/statistics', { params: { rings } }).then((r) => r.data)
  },
  config() {
    return client.get('/server/config').then((r) => r.data)
  },
  flushCache(domain) {
    return client.post('/server/cache/flush', domain ? { domain } : {}).then((r) => r.data)
  }
}

export const searchApi = {
  query(q, max = 25) {
    return client.get('/search', { params: { q, max } }).then((r) => r.data)
  }
}

export const toolsApi = {
  reverse(ip) {
    return client.get('/tools/reverse', { params: { ip } }).then((r) => r.data)
  },
  prefix(ip) {
    return client.get('/tools/prefix', { params: { ip } }).then((r) => r.data)
  },
  reverseZone(cidr) {
    return client.get('/tools/reverse-zone', { params: { cidr } }).then((r) => r.data)
  }
}

export const templatesApi = {
  list() {
    return client.get('/templates').then((r) => r.data)
  },
  get(id) {
    return client.get(`/templates/${id}`).then((r) => r.data)
  },
  create(data) {
    return client.post('/templates', data).then((r) => r.data)
  },
  update(id, data) {
    return client.put(`/templates/${id}`, data).then((r) => r.data)
  },
  remove(id) {
    return client.delete(`/templates/${id}`)
  },
  preview(id, zone) {
    return client.get(`/templates/${id}/preview`, { params: { zone } }).then((r) => r.data)
  }
}

export const groupsApi = {
  list() {
    return client.get('/groups').then((r) => r.data)
  },
  create(data) {
    return client.post('/groups', data).then((r) => r.data)
  },
  update(id, data) {
    return client.put(`/groups/${id}`, data).then((r) => r.data)
  },
  remove(id) {
    return client.delete(`/groups/${id}`)
  },
  putMembers(id, userIds) {
    return client.put(`/groups/${id}/members`, { user_ids: userIds })
  },
  putPermissions(id, permissions) {
    return client.put(`/groups/${id}/permissions`, { permissions })
  }
}

export const dyndnsApi = {
  list() {
    return client.get('/dyndns/tokens').then((r) => r.data)
  },
  create(data) {
    return client.post('/dyndns/tokens', data).then((r) => r.data)
  },
  remove(id) {
    return client.delete(`/dyndns/tokens/${id}`)
  }
}

export const apiTokensApi = {
  list() {
    return client.get('/tokens').then((r) => r.data)
  },
  create(data) {
    return client.post('/tokens', data).then((r) => r.data)
  },
  remove(id) {
    return client.delete(`/tokens/${id}`)
  }
}

export const notificationsApi = {
  test(to) {
    return client.post('/notifications/test', to ? { to } : {}).then((r) => r.data)
  }
}
