import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import client from '../api/client.js'

export const useCapabilitiesStore = defineStore('capabilities', () => {
  const data = ref(null)
  const loaded = ref(false)

  async function load() {
    if (loaded.value) return
    try {
      const res = await client.get('/capabilities')
      data.value = res.data
    } catch {
      data.value = { features: {} }
    } finally {
      loaded.value = true
    }
  }

  function enabled(name) {
    if (!loaded.value) return true
    if (!data.value || !data.value.features) return true
    if (!(name in data.value.features)) return true
    return data.value.features[name] === true
  }

  const powerdns = computed(() => data.value?.powerdns || {})

  return { data, loaded, load, enabled, powerdns }
})
