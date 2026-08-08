import { useAuthStore } from '@/stores/auth'
import { router } from '@/router'

export class ApiError extends Error {
  readonly status: number
  constructor(message: string, status: number) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  const auth = useAuthStore()
  const headers: Record<string, string> = {
    Accept: 'application/json',
    ...(init.body ? { 'Content-Type': 'application/json' } : {}),
    ...((init.headers as Record<string, string>) || {}),
  }
  if (auth.token) headers.Authorization = `Bearer ${auth.token}`

  const res = await fetch(path, { ...init, headers })
  if (res.status === 401) {
    auth.clear()
    void router.replace({ name: 'pair' })
    throw new ApiError('unauthorized', 401)
  }
  if (!res.ok) {
    const body = (await res.json().catch(() => ({}))) as { error?: string }
    throw new ApiError(body.error || res.statusText || `HTTP ${res.status}`, res.status)
  }
  if (res.status === 204) return undefined as T
  const ct = res.headers.get('Content-Type') || ''
  if (ct.includes('application/json')) return res.json() as Promise<T>
  return (await res.text()) as T
}

export async function exchangePairCode(code: string): Promise<{ token: string; device_id: string }> {
  const res = await fetch('/v1/pair/exchange', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
    body: JSON.stringify({ code: code.trim() }),
  })
  const body = (await res.json().catch(() => ({}))) as {
    token?: string
    device_id?: string
    error?: string
  }
  if (!res.ok || !body.token) throw new ApiError(body.error || '配对失败', res.status)
  return { token: body.token, device_id: body.device_id || '' }
}
