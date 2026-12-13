// Лёгкая локализация без внешних зависимостей и без eval:
// строгий CSP панели (script-src 'self') несовместим с рантайм-компиляцией
// сообщений vue-i18n, поэтому словари читаются напрямую.
import { ref } from 'vue'
import ru from './ru.js'
import en from './en.js'

const MESSAGES = { ru, en }
const SUPPORTED = ['ru', 'en']

function initialLocale() {
  try {
    const saved = localStorage.getItem('pdns-locale')
    if (saved === 'ru' || saved === 'en') return saved
  } catch {
    // localStorage может быть недоступен (приватный режим)
  }
  return 'en'
}

const locale = ref(initialLocale())

if (typeof document !== 'undefined') {
  document.documentElement.setAttribute('lang', locale.value)
}

function lookup(dict, key) {
  return key.split('.').reduce((acc, part) => {
    if (acc && typeof acc === 'object') return acc[part]
    return undefined
  }, dict)
}

const warned = new Set()

// t('area.key') или t('area.key', { name: 'value' })
function t(key, params) {
  let value = lookup(MESSAGES[locale.value], key)
  if (value === undefined) {
    value = lookup(MESSAGES.en, key)
  }
  if (value === undefined) {
    if (!warned.has(key)) {
      warned.add(key)
      console.warn('i18n: нет ключа', key)
    }
    return key
  }
  if (params) {
    return String(value).replace(/\{(\w+)\}/g, (match, name) =>
      params[name] !== undefined && params[name] !== null ? String(params[name]) : match
    )
  }
  return String(value)
}

// useI18n() — единая точка входа для компонентов: const { t, locale } = useI18n()
export function useI18n() {
  return { t, locale, locales: SUPPORTED }
}

export function setLocale(value) {
  if (!SUPPORTED.includes(value)) return
  locale.value = value
  try {
    localStorage.setItem('pdns-locale', value)
  } catch {
    // игнорируем недоступное хранилище
  }
  if (typeof document !== 'undefined') {
    document.documentElement.setAttribute('lang', value)
  }
}

// Совместимость с обращением i18n.global.t(...) из обычных модулей
// (например, из composables/useDnsValidation.js).
const i18n = {
  global: { t, locale },
  install(app) {
    app.config.globalProperties.$t = t
    app.config.globalProperties.$i18n = i18n.global
  }
}

export default i18n
