import { onMounted, ref } from 'vue'
import { healthApi } from '../api/index.js'

export function formatBuildDate(value) {
  if (!value || value === 'unknown') return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString()
}

export function useBuildInfo() {
  const buildInfo = ref({ version: '', buildDate: '', loaded: false })

  async function loadBuildInfo() {
    try {
      const data = await healthApi.check()
      buildInfo.value = {
        version: data.version || '',
        buildDate: data.build_date || '',
        loaded: true
      }
    } catch {
      buildInfo.value = { version: '', buildDate: '', loaded: true }
    }
  }

  onMounted(loadBuildInfo)

  return { buildInfo, loadBuildInfo }
}
