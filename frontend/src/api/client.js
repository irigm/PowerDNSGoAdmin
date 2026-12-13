import axios from 'axios'

let authStoreInstance = null
let routerInstance = null

export function setAuthStore(store) {
  authStoreInstance = store
}

export function setRouter(router) {
  routerInstance = router
}

const client = axios.create({
  baseURL: '/api',
  withCredentials: true
})

let refreshPromise = null

client.interceptors.response.use(
  (response) => response,
  async (error) => {
    const originalRequest = error.config

    if (
      error.response &&
      error.response.status === 401 &&
      !originalRequest._retry &&
      !['/auth/login', '/auth/refresh', '/auth/totp'].some(
        (p) => originalRequest.url && originalRequest.url.includes(p)
      )
    ) {
      originalRequest._retry = true

      if (!refreshPromise) {
        refreshPromise = client
          .post('/auth/refresh')
          .then((res) => {
            refreshPromise = null
            return res
          })
          .catch((err) => {
            refreshPromise = null
            throw err
          })
      }

      try {
        await refreshPromise
        return client(originalRequest)
      } catch (refreshError) {
        if (authStoreInstance) {
          authStoreInstance.forceLogout()
        }
        if (routerInstance && routerInstance.currentRoute.value.name !== 'login') {
          routerInstance.push({
            path: '/login',
            query: { redirect: routerInstance.currentRoute.value.fullPath }
          })
        }
        return Promise.reject(refreshError)
      }
    }

    return Promise.reject(error)
  }
)

export default client
