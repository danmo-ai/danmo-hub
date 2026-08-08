import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { api } from '@/api/client'
import { useAuthStore } from '@/stores/auth'

export interface Session {
  id: string
  title?: string
  status?: string
}

export interface StreamEvent {
  seq: number
  type: string
  sessionId?: string
  turnId?: string
  payload?: unknown
  createdAt?: string
}

function asPayload(ev: StreamEvent): Record<string, unknown> {
  const p = ev.payload
  if (!p) return {}
  if (typeof p === 'object') return p as Record<string, unknown>
  try {
    return JSON.parse(String(p)) as Record<string, unknown>
  } catch {
    return {}
  }
}

function textFrom(p: Record<string, unknown>): string {
  return String(p.text || p.content || p.message || p.delta || p.question || p.description || '')
}

export const useSessionsStore = defineStore('sessions', () => {
  const sessions = ref<Session[]>([])
  const currentId = ref<string | null>(null)
  const events = ref<StreamEvent[]>([])
  const knownSeqs = ref(new Set<number>())
  const lastSeq = ref(0)
  const decided = ref(new Set<string>())
  const resolvedAsks = ref(new Set<string>())
  const offline = ref(false)
  const error = ref('')
  const busy = ref(false)
  let streamAbort: AbortController | null = null

  const current = computed(() => sessions.value.find((s) => s.id === currentId.value) || null)

  async function loadSessions() {
    try {
      const list = await api<Session[]>('/api/v1/sessions')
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

  function resetStream() {
    events.value = []
    knownSeqs.value = new Set()
    lastSeq.value = 0
    decided.value = new Set()
    resolvedAsks.value = new Set()
    streamAbort?.abort()
    streamAbort = null
  }

  function mergeEvents(list: StreamEvent[]): boolean {
    let changed = false
    for (const ev of list || []) {
      if (!ev || typeof ev.seq !== 'number') continue
      if (knownSeqs.value.has(ev.seq)) continue
      knownSeqs.value.add(ev.seq)
      events.value.push(ev)
      if (ev.seq > lastSeq.value) lastSeq.value = ev.seq
      changed = true
      if (ev.type === 'permission.decided') {
        const p = asPayload(ev)
        const id = String(p.approvalId || p.id || '')
        if (id) decided.value.add(id)
      }
    }
    if (changed) events.value.sort((a, b) => a.seq - b.seq)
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

  async function decide(approvalId: string, approved: boolean) {
    await api(`/api/v1/approvals/${approvalId}/decide`, {
      method: 'POST',
      body: JSON.stringify({ approved, scope: 'once' }),
    })
    decided.value.add(approvalId)
  }

  async function resolveAsk(askId: string, answer: string) {
    await api(`/api/v1/asks/${askId}/resolve`, {
      method: 'POST',
      body: JSON.stringify({ answer }),
    })
    resolvedAsks.value.add(askId)
  }

  const timeline = computed(() => {
    const items: Array<
      | { kind: 'msg'; key: string; variant: 'user' | 'agent' | 'system'; text: string }
      | { kind: 'approval'; key: string; id: string; description: string }
      | { kind: 'ask'; key: string; id: string; question: string }
    > = []
    for (const ev of events.value) {
      const p = asPayload(ev)
      if (ev.type === 'user.message') {
        items.push({
          kind: 'msg',
          key: `u-${ev.seq}`,
          variant: 'user',
          text: textFrom(p) || '(消息)',
        })
      } else if (ev.type === 'agent.message') {
        const t = textFrom(p)
        if (t) items.push({ kind: 'msg', key: `a-${ev.seq}`, variant: 'agent', text: t })
      } else if (ev.type === 'agent.thinking') {
        const t = textFrom(p)
        if (t) items.push({ kind: 'msg', key: `t-${ev.seq}`, variant: 'system', text: `思考 · ${t}` })
      } else if (
        ev.type === 'tool.pending' ||
        ev.type === 'tool.running' ||
        ev.type === 'tool.completed' ||
        ev.type === 'tool.error'
      ) {
        const name = String(p.name || p.tool || 'tool')
        items.push({
          kind: 'msg',
          key: `tool-${ev.seq}`,
          variant: 'system',
          text: `${name} · ${ev.type.split('.')[1]}`,
        })
      } else if (ev.type === 'permission.ask') {
        const id = String(p.approvalId || p.id || '')
        if (id && !decided.value.has(id)) {
          items.push({
            kind: 'approval',
            key: `ap-${ev.seq}`,
            id,
            description: String(p.description || p.name || '工具调用'),
          })
        }
      } else if (ev.type === 'ask_user.pending') {
        const id = String(p.askId || p.id || p.callId || '')
        if (id && !resolvedAsks.value.has(id)) {
          items.push({
            kind: 'ask',
            key: `ask-${ev.seq}`,
            id,
            question: String(p.question || p.prompt || textFrom(p) || '请输入回答'),
          })
        }
      } else if (ev.type === 'turn.failed' || ev.type === 'error') {
        items.push({
          kind: 'msg',
          key: `err-${ev.seq}`,
          variant: 'system',
          text: textFrom(p) || ev.type,
        })
      }
    }
    return items
  })

  return {
    sessions,
    currentId,
    current,
    events,
    timeline,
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
