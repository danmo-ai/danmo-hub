/** Stream → timeline shaping (aligned with DanQing-Teams useStreamTurns / SessionWorkspace). */

export interface StreamEvent {
  seq: number
  type: string
  sessionId?: string
  turnId?: string
  payload?: unknown
  createdAt?: string
}

export interface ToolCard {
  callId: string
  name: string
  description: string
  status: string
  inputStr: string
  output: string
  error: string
  seq: number
}

export type TimelineItem =
  | { kind: 'msg'; key: string; seq: number; variant: 'user' | 'agent' | 'system'; text: string }
  | { kind: 'thinking'; key: string; seq: number; text: string; running: boolean }
  | { kind: 'tool_group'; key: string; seq: number; cards: ToolCard[] }
  | {
      kind: 'approval'
      key: string
      seq: number
      id: string
      payload: Record<string, unknown>
      decided: boolean
    }
  | { kind: 'ask'; key: string; seq: number; id: string; question: string }

export function asPayload(ev: { payload?: unknown }): Record<string, unknown> {
  const p = ev.payload
  if (!p) return {}
  if (typeof p === 'object' && !Array.isArray(p)) return p as Record<string, unknown>
  try {
    return JSON.parse(String(p)) as Record<string, unknown>
  } catch {
    return {}
  }
}

export function textFrom(p: Record<string, unknown>): string {
  return String(p.text || p.content || p.message || p.delta || p.question || p.description || '')
}

function toolInputRaw(p: Record<string, unknown>): string {
  const input = p.input ?? p.arguments ?? p.args
  if (!input) return ''
  try {
    return JSON.stringify(input, null, 2)
  } catch {
    return String(input)
  }
}

export function mergeToolCard(toolCards: Record<string, ToolCard>, ev: StreamEvent) {
  const p = asPayload(ev)
  const callId = String(p.callId ?? '')
  if (!callId) return

  const inputStr = toolInputRaw(p)
  const existing = toolCards[callId]

  if (existing) {
    if (inputStr) existing.inputStr = inputStr
    if (p.description) existing.description = String(p.description)
    if (ev.type === 'tool.pending') existing.status = 'pending'
    else if (ev.type === 'tool.running') existing.status = 'running'
    else if (ev.type === 'tool.completed') {
      existing.status = 'completed'
      existing.output = String(p.output ?? '')
    } else if (ev.type === 'tool.error') {
      const errMsg = String(p.error ?? '')
      existing.status = errMsg === 'cancelled' || /context canceled/i.test(errMsg) ? 'cancelled' : 'error'
      existing.error = errMsg
    }
    return
  }

  let status = 'pending'
  if (ev.type === 'tool.running') status = 'running'
  else if (ev.type === 'tool.completed') status = 'completed'
  else if (ev.type === 'tool.error') {
    const errMsg = String(p.error ?? '')
    status = errMsg === 'cancelled' || /context canceled/i.test(errMsg) ? 'cancelled' : 'error'
  }

  toolCards[callId] = {
    callId,
    name: String(p.name ?? ''),
    description: String(p.description ?? ''),
    status,
    inputStr: inputStr || '',
    output: String(p.output ?? ''),
    error: String(p.error ?? ''),
    seq: ev.seq,
  }
}

/** Aggregate consecutive synthetic tool-card events into a group row. */
export function groupConsecutiveToolCards(events: StreamEvent[]): StreamEvent[] {
  const out: StreamEvent[] = []
  let i = 0
  while (i < events.length) {
    const ev = events[i]
    if (ev.type !== '__tool_card__') {
      out.push(ev)
      i++
      continue
    }
    const start = i
    while (i < events.length && events[i].type === '__tool_card__') i++
    const run = events.slice(start, i)
    const cards = run.map((e) => e.payload as ToolCard)
    out.push({
      seq: run[0].seq,
      type: '__tool_group__',
      sessionId: run[0].sessionId,
      turnId: run[0].turnId,
      createdAt: run[0].createdAt,
      payload: { cards, seq: run[0].seq },
    })
  }
  return out
}

/**
 * Resolve approval IDs that are no longer actionable (permission.decided, or
 * tool progressed past pending for the linked callId).
 */
export function collectDecidedApprovalIds(events: StreamEvent[]): Set<string> {
  const decided = new Set<string>()
  const askByCallId = new Map<string, string>()
  let lastPending: { callId: string; name: string; description: string } | null = null

  for (const e of events) {
    const p = asPayload(e)
    if (e.type === 'tool.pending') {
      const callId = String(p.callId ?? '')
      if (callId) {
        lastPending = {
          callId,
          name: String(p.name ?? ''),
          description: String(p.description ?? ''),
        }
      }
      continue
    }
    if (e.type === 'permission.ask') {
      const approvalId = String(p.approvalId ?? p.id ?? '')
      if (!approvalId) continue
      const callId = String(p.callId ?? '')
      if (callId) askByCallId.set(callId, approvalId)
      else if (
        lastPending &&
        lastPending.name === String(p.tool ?? p.name ?? '') &&
        lastPending.description === String(p.description ?? '')
      ) {
        askByCallId.set(lastPending.callId, approvalId)
      }
      continue
    }
    if (e.type === 'permission.decided') {
      const approvalId = String(p.approvalId ?? p.id ?? '')
      if (approvalId) decided.add(approvalId)
      continue
    }
    if (e.type === 'tool.running' || e.type === 'tool.completed' || e.type === 'tool.error') {
      const callId = String(p.callId ?? '')
      const approvalId = callId ? askByCallId.get(callId) : undefined
      if (approvalId) decided.add(approvalId)
    }
  }
  return decided
}

const NOISE_TYPES = new Set([
  'turn.started',
  'turn.ended',
  'turn.failed',
  'step.started',
  'step.ended',
  'llm.usage',
])

/** Shape raw stream events: merge tools → cards → consecutive groups. */
function shapeStream(events: StreamEvent[]): { events: StreamEvent[]; turnRunning: boolean } {
  const toolCards: Record<string, ToolCard> = {}
  const kept: StreamEvent[] = []
  let turnRunning = false

  for (const ev of events) {
    if (ev.type === 'turn.started') {
      turnRunning = true
      continue
    }
    if (ev.type === 'turn.ended' || ev.type === 'turn.failed') {
      const endedAsCancelled = String(asPayload(ev).status ?? '') === 'cancelled'
      for (const card of Object.values(toolCards)) {
        if (card.status === 'running' || card.status === 'pending') {
          card.status = endedAsCancelled ? 'cancelled' : 'error'
          if (!card.error) card.error = endedAsCancelled ? 'cancelled' : 'interrupted'
        }
      }
      turnRunning = false
      continue
    }
    if (ev.type.startsWith('tool.')) {
      mergeToolCard(toolCards, ev)
      continue
    }
    if (NOISE_TYPES.has(ev.type)) continue
    kept.push(ev)
  }

  // Also treat in-flight tools as "running" even if turn.started was missed.
  if (Object.values(toolCards).some((c) => c.status === 'running' || c.status === 'pending')) {
    turnRunning = true
  }

  for (const card of Object.values(toolCards)) {
    const idx = kept.findIndex((e) => e.seq > card.seq)
    const synth: StreamEvent = {
      seq: card.seq,
      type: '__tool_card__',
      payload: card,
    }
    if (idx === -1) kept.push(synth)
    else kept.splice(idx, 0, synth)
  }

  kept.sort((a, b) => a.seq - b.seq)
  return { events: groupConsecutiveToolCards(kept), turnRunning }
}
export function buildTimeline(
  events: StreamEvent[],
  decidedIds: Set<string>,
  resolvedAskIds: Set<string>,
): TimelineItem[] {
  const { events: shaped, turnRunning } = shapeStream(events)
  const items: TimelineItem[] = []

  for (const ev of shaped) {
    const p = asPayload(ev)
    if (ev.type === 'user.message') {
      items.push({
        kind: 'msg',
        key: `u-${ev.seq}`,
        seq: ev.seq,
        variant: 'user',
        text: textFrom(p) || '(消息)',
      })
    } else if (ev.type === 'agent.message') {
      const t = textFrom(p)
      if (t) {
        items.push({ kind: 'msg', key: `a-${ev.seq}`, seq: ev.seq, variant: 'agent', text: t })
      }
    } else if (ev.type === 'agent.thinking') {
      const t = textFrom(p)
      if (t) {
        items.push({
          kind: 'thinking',
          key: `t-${ev.seq}`,
          seq: ev.seq,
          text: t,
          running: turnRunning,
        })
      }
    } else if (ev.type === '__tool_group__') {
      const cards = Array.isArray(p.cards) ? (p.cards as ToolCard[]) : []
      if (cards.length) {
        items.push({
          kind: 'tool_group',
          key: `tg-${ev.seq}`,
          seq: ev.seq,
          cards,
        })
      }
    } else if (ev.type === 'permission.ask') {
      const id = String(p.approvalId || p.id || '')
      if (id) {
        items.push({
          kind: 'approval',
          key: `ap-${ev.seq}`,
          seq: ev.seq,
          id,
          payload: p,
          decided: decidedIds.has(id),
        })
      }
    } else if (ev.type === 'ask_user.pending') {
      const id = String(p.askId || p.id || p.callId || '')
      if (id && !resolvedAskIds.has(id)) {
        items.push({
          kind: 'ask',
          key: `ask-${ev.seq}`,
          seq: ev.seq,
          id,
          question: String(p.question || p.prompt || textFrom(p) || '请输入回答'),
        })
      }
    } else if (ev.type === 'error') {
      items.push({
        kind: 'msg',
        key: `err-${ev.seq}`,
        seq: ev.seq,
        variant: 'system',
        text: textFrom(p) || ev.type,
      })
    }
  }

  return items
}

export function approvalReasonLabel(payload: Record<string, unknown>): string {
  const reason = String(payload.reason ?? '')
  const domain = String(payload.domain ?? '')
  switch (reason) {
    case 'network':
      return '需要完全出站（deny 逃生）'
    case 'network_domain':
      return domain ? `允许域名 ${domain}` : '允许新域名'
    case 'dangerous_command':
      return '危险命令'
    case 'unsandboxed':
      return '未隔离环境'
    case 'desktop_control':
      return '桌面控制（鼠标/键盘/截屏）'
    default:
      return '需要确认'
  }
}

export function approvalAllowsSession(payload: Record<string, unknown>): boolean {
  const opts = payload.scopeOptions
  if (Array.isArray(opts)) return opts.includes('session')
  const reason = String(payload.reason ?? '')
  return reason === 'network' || reason === 'network_domain'
}

export function approvalSessionButtonLabel(payload: Record<string, unknown>): string {
  const reason = String(payload.reason ?? '')
  if (reason === 'network_domain') return '本会话允许此域名'
  if (reason === 'network') return '本会话允许完全出站'
  return '本会话允许'
}

export function toolGroupNameSummary(cards: ToolCard[]): string {
  const countsByName = new Map<string, number>()
  for (const c of cards) {
    const name = c.name || 'tool'
    countsByName.set(name, (countsByName.get(name) ?? 0) + 1)
  }
  const parts = [...countsByName.entries()].map(([name, n]) => (n > 1 ? `${name} ×${n}` : name))
  if (parts.length <= 3) return parts.join(', ')
  return `${parts.slice(0, 3).join(', ')} +${parts.length - 3}`
}
