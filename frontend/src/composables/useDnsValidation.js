const MAX_TTL = 86400 * 7
const MIN_TTL = 30
const DEFAULT_TTL = 3600

// Разрешённые символы метки: буквы, цифры, дефис и подчёркивание
// (последнее нужно для _dmarc, _acme-challenge и т.п.). Первая метка может
// быть «*».
function isFqdn(name) {
  if (!name || name.length > 253) return false
  const parts = name.replace(/\.$/, '').split('.')
  if (parts.length === 0) return false
  for (let i = 0; i < parts.length; i += 1) {
    const part = parts[i]
    if (i === 0 && part === '*') continue
    if (part.length === 0 || part.length > 63) return false
    if (!/^[a-zA-Z0-9_-]+$/.test(part)) return false
    if (part.startsWith('-') || part.endsWith('-')) return false
  }
  return true
}

function isIPv4(addr) {
  const parts = addr.split('.')
  if (parts.length !== 4) return false
  return parts.every((p) => {
    if (!/^\d{1,3}$/.test(p)) return false
    const n = parseInt(p, 10)
    return n >= 0 && n <= 255
  })
}

function isIPv6(addr) {
  if (!addr.includes(':')) return false
  if ((addr.match(/::/g) || []).length > 1) return false
  const groups = addr.split(':')
  if (groups.length > 8) return false
  return groups.every((g) => /^[0-9a-fA-F]{0,4}$/.test(g))
}

function normalizeFqdn(name) {
  return name.endsWith('.') ? name : `${name}.`
}

// Зона всегда в виде FQDN в нижнем регистре.
function zoneFqdn(zoneName) {
  const z = (zoneName || '').trim().toLowerCase()
  if (!z) return ''
  return z.endsWith('.') ? z : `${z}.`
}

function inZone(name, zone) {
  if (!zone) return true
  const n = normalizeFqdn(name).toLowerCase()
  return n === zone || n.endsWith(`.${zone}`)
}

// Имя без завершающей точки считается относительным и дополняется зоной
// (совпадает с поведением бэкенда). Имя с точкой — абсолютное.
function resolveRecordName(name, zone) {
  const raw = (name || '').trim()
  if (!raw || raw === '@') return zone
  if (raw.endsWith('.')) return normalizeFqdn(raw)
  const lower = raw.toLowerCase()
  if (zone && (lower === zone.replace(/\.$/, '') || lower.endsWith(`.${zone}`))) {
    return normalizeFqdn(raw)
  }
  return normalizeFqdn(zone ? `${raw}.${zone}` : raw)
}

function validateTtl(ttl) {
  if (ttl === '' || ttl === null || ttl === undefined) {
    return { error: null, value: DEFAULT_TTL }
  }
  const value = typeof ttl === 'number' ? ttl : parseInt(ttl, 10)
  if (isNaN(value)) {
    return { error: i18n.global.t('misc.ttl_must_be_a_number'), value: DEFAULT_TTL }
  }
  if (value < MIN_TTL || value > MAX_TTL) {
    return { error: i18n.global.t('misc2.m_ttl_must_be_in_range_a_b', { a: MIN_TTL, b: MAX_TTL }), value }
  }
  return { error: null, value }
}

// Канонический ключ записи для сравнения с существующими (регистр и точка).
function recordKey(name, type, content) {
  return `${normalizeFqdn(name).toLowerCase()}|${String(type).toUpperCase()}|${String(content || '').trim()}`
}

export function useDnsValidation() {
  function validateRecord(record, options = {}) {
    const { zoneName = '', existingRecords = [], editing = false, original = null } = options
    const errors = {}
    const zone = zoneFqdn(zoneName)

    let { name, type, ttl, content } = record
    type = (type || '').toUpperCase()

    if (!type) {
      return {
        ok: false,
        errors: { type: i18n.global.t('misc.specify_the_record_type') },
        normalized: { name, ttl: DEFAULT_TTL, content }
      }
    }

    // Имя
    if (!name || String(name).trim() === '' || String(name).trim() === '@') {
      name = zone
    } else {
      name = String(name).trim()
      if (!isFqdn(name)) {
        errors.name = i18n.global.t('misc.invalid_fqdn')
      } else {
        name = resolveRecordName(name, zone)
        if (!inZone(name, zone)) {
          errors.name = i18n.global.t('misc2.m_the_name_must_be_inside_zone_z', { zone: zone })
        }
      }
    }

    // TTL
    const ttlResult = validateTtl(ttl)
    ttl = ttlResult.value
    if (ttlResult.error) {
      errors.ttl = ttlResult.error
    }

    // Значение
    let value = content === null || content === undefined ? '' : String(content).trim()
    if (!value) {
      errors.content = i18n.global.t('misc.value_is_required')
    }

    switch (type) {
      case 'A':
        if (value && !isIPv4(value)) {
          errors.content = i18n.global.t('misc.invalid_ipv4_address')
        }
        break
      case 'AAAA':
        if (value && !isIPv6(value)) {
          errors.content = i18n.global.t('misc.invalid_ipv6_address')
        }
        break
      case 'CNAME':
      case 'NS':
      case 'PTR':
        if (value && !isFqdn(value)) {
          errors.content = i18n.global.t('misc.invalid_fqdn_name')
        } else if (value) {
          content = normalizeFqdn(value)
        }
        break
      case 'MX': {
        const match = value.match(/^(\d+)\s+(\S+)$/)
        if (!match) {
          errors.content = i18n.global.t('misc.format_priority_host_e_g_10_mail')
        } else if (parseInt(match[1], 10) > 65535) {
          errors.content = i18n.global.t('misc.priority_must_be_in_range_0_6553')
        } else if (!isFqdn(match[2])) {
          errors.content = i18n.global.t('misc.invalid_host_fqdn')
        } else {
          content = `${parseInt(match[1], 10)} ${normalizeFqdn(match[2])}`
        }
        break
      }
      case 'SRV': {
        const match = value.match(/^(\d+)\s+(\d+)\s+(\d+)\s+(\S+)$/)
        if (!match) {
          errors.content = i18n.global.t('misc.format_priority_weight_port_targ')
        } else if ([match[1], match[2], match[3]].some((n) => parseInt(n, 10) > 65535)) {
          errors.content = i18n.global.t('misc.priority_weight_and_port_0_65535')
        } else if (!isFqdn(match[4])) {
          errors.content = i18n.global.t('misc.invalid_target_fqdn')
        } else {
          content = `${parseInt(match[1], 10)} ${parseInt(match[2], 10)} ${parseInt(match[3], 10)} ${normalizeFqdn(match[4])}`
        }
        break
      }
      case 'CAA': {
        const match = value.match(/^(\d+)\s+(issue|issuewild|iodef|contactemail|contactphone)\s+"([^"]*)"$/i)
        if (!match) {
          errors.content = i18n.global.t('misc2.m_format_flags_tag_value_e_g_0_i')
        } else if (parseInt(match[1], 10) > 255) {
          errors.content = i18n.global.t('misc.flags_0_255')
        } else if (!match[3].trim()) {
          errors.content = i18n.global.t('misc.caa_value_cannot_be_empty')
        } else {
          content = `${parseInt(match[1], 10)} ${match[2].toLowerCase()} "${match[3]}"`
        }
        break
      }
      case 'TXT':
        if (value && !(value.startsWith('"') && value.endsWith('"'))) {
          content = `"${value}"`
        } else {
          content = value
        }
        break
      case 'SOA': {
        const parts = value.split(/\s+/)
        if (parts.length !== 7) {
          errors.content = i18n.global.t('misc.soa_format_mname_rname_serial_re')
        } else if (!isFqdn(parts[0]) || !isFqdn(parts[1])) {
          errors.content = i18n.global.t('misc.invalid_names_in_soa')
        } else if (parts.slice(2).some((n) => !/^\d+$/.test(n))) {
          errors.content = i18n.global.t('misc.soa_numeric_fields_must_be_integ')
        }
        break
      }
      default:
        break
    }

    // Конфликты с существующими записями зоны (сервер — источник истины).
    if (!errors.content && !errors.name && type && value) {
      const nameLc = normalizeFqdn(name).toLowerCase()
      const originalKey = original
        ? recordKey(original.name || '', original.type || '', original.content)
        : null

      const others = existingRecords.filter(
        (r) =>
          !(editing && originalKey && recordKey(r.name, r.type, r.content) === originalKey)
      )
      const atName = others.filter((r) => normalizeFqdn(r.name).toLowerCase() === nameLc)

      if (type === 'CNAME') {
        if (atName.some((r) => (r.type || '').toUpperCase() !== 'CNAME')) {
          errors.content = i18n.global.t('misc.a_cname_cannot_coexist_with_othe')
        }
      } else if (atName.some((r) => (r.type || '').toUpperCase() === 'CNAME')) {
        errors.content = i18n.global.t('misc.a_cname_already_exists_at_this_n')
      }

      if (!errors.content && atName.some((r) => recordKey(r.name, r.type, r.content) === recordKey(name, type, content))) {
        errors.content = i18n.global.t('misc.such_a_record_already_exists')
      }
    }

    const ok = Object.keys(errors).length === 0
    return { ok, errors, normalized: { name, type, ttl, content } }
  }

  return { validateRecord, resolveRecordName, zoneFqdn }
}
