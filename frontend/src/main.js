import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import router from './router'
import i18n from './i18n/index.js'
import { useAuthStore } from './stores/auth.js'
import { useThemeStore } from './stores/theme.js'
import { useCapabilitiesStore } from './stores/capabilities.js'
import { setAuthStore, setRouter } from './api/client.js'
import './style.css'

const pinia = createPinia()
const app = createApp(App)
app.use(pinia)
app.use(router)
app.use(i18n)

const authStore = useAuthStore()
setAuthStore(authStore)
setRouter(router)

const themeStore = useThemeStore()
themeStore.init()

const capsStore = useCapabilitiesStore()
capsStore.load()

app.mount('#app')
