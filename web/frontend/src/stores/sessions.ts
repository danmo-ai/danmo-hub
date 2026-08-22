import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { api } from '@/api/client'
import { useAuthStore } from '@/stores/auth'
import {
  buildTimeline,
  collectDecidedApprovalIds,
  type StreamEvent,
  type TimelineItem,
} from '@/lib/streamTimeline'

export interface Session {
  id: string
  title?: string
  content?: string
  status?: string
  projectId?: string
}

/** Same display rule as DanQing-Teams LeftRail / ActiveSessionsBar. */
export function sessionDisplayTitle(s: Pick<Session, 'id' | 'title' | 'content'>, max = 40): string {
  const text = (s.title ?? s.content ?? '').trim()
  if (!text) return '未命名任务'
  return text.length > max ? text.slice(0, max) : text
}

export type { StreamEvent, TimelineItem }

export const useSessionsStore = defineStore('sessions', () => {
  const sessions = ref<Session[]>([])
  const currentId = ref<string | null>(null)
  const events = ref<StreamEvent[]>([])
  const knownSeqs = ref(new Set<number>())
  const lastSeq = ref(0)
  const decided = ref(new Set<string>())
  const resolvedAsks = ref(new Set<string>())
  const deciding = ref(new Set<string>())
  const offline = ref(false)
  const error = ref('')
  const busy = ref(false)
  let streamAbort: AbortController | null = null

  const current = computed(() => sessions.value.find((s) => s.id === currentId.value) || null)

  async function loadSessions(projectId?: string) {
    try {
      const path = projectId
        ? `/api/v1/projects/${encodeURIComponent(projectId)}/sessions`
        : '/api/v1/sessions'
      const list = await api<Session[]>(path)
      sessions.value = Array.isArray(list) ? list : []
      offline.value = false
      error.value = ''
    } catch (e) {
      const err = e as { status?: number; message?: string }
      offline.value = err.status === 503
      error.value = err.message || '加载失败'
      throw e
    }
  }

  function hydrateDecided() {
    for (const id of collectDecidedApprovalIds(events.value)) {
      decided.value.add(id)
    }
    decided.value = new Set(decided.value)
  }

  function resetStream() {
    events.value = []
    knownSeqs.value = new Set()
    lastSeq.value = 0
    decided.value = new Set()
    resolvedAsks.value = new Set()
    deciding.value = new Set()
    streamAbort?.abort()
    streamAbort = null
  }

  function mergeEvents(list: StreamEvent[]): boolean {
    let changed = false
    let shouldHydrate = false
    for (const ev of list || []) {
      if (!ev || typeof ev.seq !== 'number') continue
      if (knownSeqs.value.has(ev.seq)) continue
      knownSeqs.value.add(ev.seq)
      events.value.push(ev)
      if (ev.seq > lastSeq.value) lastSeq.value = ev.seq
      changed = true
      if (
        ev.type === 'permission.decided' ||
        ev.type === 'tool.running' ||
        ev.type === 'tool.completed' ||
        ev.type === 'tool.error'
      ) {
        shouldHydrate = true
      }
      if (ev.type === 'tool.completed') {
        const p = ev.payload as Record<string, unknown> | null
        if (p?.name === 'ask_user' && typeof p.callId === 'string') {
          resolvedAsks.value.add(p.callId)
          resolvedAsks.value = new Set(resolvedAsks.value)
        }
      }
    }
    if (changed) events.value.sort((a, b) => a.seq - b.seq)
    if (shouldHydrate || changed) hydrateDecided()
    return changed
  }

  async function pollEvents(sessionId: string) {
    const list = await api<StreamEvent[]>(`/api/v1/sessions/${sessionId}/events/poll?since=0`)
    mergeEvents(Array.isArray(list) ? list : [])
  }

  async function subscribeSSE(sessionId: string) {
    const auth = useAuthStore()
    streamAbort?.abort()
    const ac = new AbortController()
    streamAbort = ac
    const url = `/api/v1/sessions/${sessionId}/events?stream=1&since_seq=${lastSeq.value}`
    try {
      const res = await fetch(url, {
        headers: {
          Accept: 'text/event-stream',
          Authorization: `Bearer ${auth.token}`,
        },
        signal: ac.signal,
      })
      if (res.status === 401) {
        auth.clear()
        return
      }
      if (res.status === 503) {
        offline.value = true
        return
      }
      if (!res.ok || !res.body) throw new Error(`sse ${res.status}`)
      offline.value = false
      const reader = res.body.getReader()
      const dec = new TextDecoder()
      let buf = ''
      while (true) {
        const { done, value } = await reader.read()
        if (done) break
        buf += dec.decode(value, { stream: true })
        const chunks = buf.split('\n\n')
        buf = chunks.pop() || ''
        for (const chunk of chunks) {
          const dataLine = chunk
            .split('\n')
            .filter((l) => l.startsWith('data:'))
            .map((l) => l.slice(5).trimStart())
            .join('\n')
          if (!dataLine) continue
          try {
            mergeEvents([JSON.parse(dataLine) as StreamEvent])
          } catch {
            /* ignore */
          }
        }
      }
    } catch {
      if (ac.signal.aborted) return
    }
    if (currentId.value === sessionId && auth.token) {
      try {
        await pollEvents(sessionId)
      } catch {
        /* ignore */
      }
      setTimeout(() => {
        if (currentId.value === sessionId && auth.token) void subscribeSSE(sessionId)
      }, 1200)
    }
  }

  async function openSession(id: string) {
    currentId.value = id
    resetStream()
    await pollEvents(id)
    void subscribeSSE(id)
  }

  function leaveSession() {
    streamAbort?.abort()
    streamAbort = null
    currentId.value = null
  }

  async function sendMessage(text: string) {
    const sid = currentId.value
    if (!sid || !text.trim()) return
    busy.value = true
    try {
      await api(`/api/v1/sessions/${sid}/turns`, {
        method: 'POST',
        body: JSON.stringify({ userInput: text.trim() }),
      })
    } finally {
      busy.value = false
    }
  }

  async function decide(
    approvalId: string,
    approved: boolean,
    scope: 'once' | 'session' = 'once',
  ) {
    deciding.value = new Set(deciding.value).add(approvalId)
    try {
      await api(`/api/v1/approvals/${approvalId}/decide`, {
        method: 'POST',
        body: JSON.stringify({ approved, scope }),
      })
      decided.value.add(approvalId)
      decided.value = new Set(decided.value)
    } finally {
      const next = new Set(deciding.value)
      next.delete(approvalId)
      deciding.value = next
    }
  }

  async function resolveAsk(askId: string, answer: string) {
    await api(`/api/v1/asks/${askId}/resolve`, {
      method: 'POST',
      body: JSON.stringify({ answer }),
    })
    resolvedAsks.value.add(askId)
    resolvedAsks.value = new Set(resolvedAsks.value)
  }

  const timeline = computed(() => buildTimeline(events.value, decided.value, resolvedAsks.value))

  const pendingPermissions = computed(() =>
    timeline.value.filter((i): i is Extract<TimelineItem, { kind: 'approval' }> => i.kind === 'approval' && !i.decided),
  )

  const pendingAsks = computed(() =>
    timeline.value.filter((i): i is Extract<TimelineItem, { kind: 'ask' }> => i.kind === 'ask'),
  )

  return {
    sessions,
    currentId,
    current,
    events,
    timeline,
    pendingPermissions,
    pendingAsks,
    decided,
    deciding,
    offline,
    error,
    busy,
    loadSessions,
    openSession,
    leaveSession,
    sendMessage,
    decide,
    resolveAsk,
  }
})
