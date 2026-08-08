import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { exchangePairCode } from '@/api/client'

const STORAGE_KEY = 'danmo.hub.auth'

interface AuthPayload {
  token: string
  deviceId: string
}

function load(): AuthPayload | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return null
    const v = JSON.parse(raw) as AuthPayload
    if (v?.token) return v
  } catch {
    /* ignore */
  }
  return null
}

export const useAuthStore = defineStore('auth', () => {
  const auth = ref<AuthPayload | null>(load())
  const token = computed(() => auth.value?.token || '')
  const deviceId = computed(() => auth.value?.deviceId || '')
  const paired = computed(() => Boolean(auth.value?.token))

  function persist(next: AuthPayload | null) {
    auth.value = next
    if (next) localStorage.setItem(STORAGE_KEY, JSON.stringify(next))
    else localStorage.removeItem(STORAGE_KEY)
  }

  async function pair(code: string) {
    const res = await exchangePairCode(code)
    persist({ token: res.token, deviceId: res.device_id })
  }

  function clear() {
    persist(null)
  }

  return { auth, token, deviceId, paired, pair, clear }
})
