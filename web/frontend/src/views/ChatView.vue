<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ArrowLeft, Send } from '@danqing/dq-shell'
import ThinkingBlock from '@/components/ThinkingBlock.vue'
import PermissionAskBlock from '@/components/PermissionAskBlock.vue'
import ToolGroupBlock from '@/components/ToolGroupBlock.vue'
import PendingDecisions from '@/components/PendingDecisions.vue'
import { useProjectsStore } from '@/stores/projects'
import { sessionDisplayTitle, useSessionsStore } from '@/stores/sessions'

const props = defineProps<{ id: string }>()
const sessions = useSessionsStore()
const projects = useProjectsStore()
const router = useRouter()
const draft = ref('')
const askDrafts = ref<Record<string, string>>({})
const scroller = ref<HTMLElement | null>(null)
const expandedThinking = ref(new Set<number>())

const chatTitle = computed(() =>
  sessions.current ? sessionDisplayTitle(sessions.current, 36) : props.id,
)

async function boot() {
  try {
    if (!sessions.sessions.length) {
      await sessions.loadSessions(projects.selectedId || undefined)
    }
    await sessions.openSession(props.id)
    expandedThinking.value = new Set()
    await scrollBottom()
  } catch (e) {
    sessions.error = e instanceof Error ? e.message : '打开会话失败'
  }
}

async function scrollBottom() {
  await nextTick()
  if (scroller.value) scroller.value.scrollTop = scroller.value.scrollHeight
}

onMounted(() => {
  void boot()
})

onBeforeUnmount(() => {
  sessions.leaveSession()
})

watch(
  () => sessions.timeline.length,
  () => {
    void scrollBottom()
  },
)

watch(
  () => props.id,
  () => {
    void boot()
  },
)

async function send() {
  const text = draft.value
  draft.value = ''
  try {
    await sessions.sendMessage(text)
  } catch (e) {
    sessions.error = e instanceof Error ? e.message : '发送失败'
  }
}

function back() {
  sessions.leaveSession()
  const projectId = sessions.current?.projectId || projects.selectedId
  if (projectId) {
    void router.push({ name: 'sessions', params: { projectId } })
    return
  }
  void router.push({ name: 'projects' })
}

function toggleThinking(seq: number) {
  if (expandedThinking.value.has(seq)) expandedThinking.value.delete(seq)
  else expandedThinking.value.add(seq)
  expandedThinking.value = new Set(expandedThinking.value)
}

function isThinkingExpanded(seq: number) {
  return expandedThinking.value.has(seq)
}

async function onDecide(id: string, decision: 'allow' | 'deny', scope: 'once' | 'session') {
  try {
    await sessions.decide(id, decision === 'allow', scope)
  } catch (e) {
    sessions.error = e instanceof Error ? e.message : '审批失败'
  }
}

async function onResolve(id: string, answer: string) {
  try {
    await sessions.resolveAsk(id, answer)
    const next = { ...askDrafts.value }
    delete next[id]
    askDrafts.value = next
  } catch (e) {
    sessions.error = e instanceof Error ? e.message : '提交失败'
  }
}
</script>

<template>
  <section class="dq-mobile-page dq-mobile-page--flush">
    <DqAppBar
      :title="chatTitle"
      :subtitle="sessions.offline ? 'PC 离线' : '已连接 · 事件流'"
    >
      <template #leading>
        <DqIconButton label="返回" @click="back">
          <ArrowLeft :size="18" />
        </DqIconButton>
      </template>
    </DqAppBar>

    <DqAlert v-if="sessions.error" type="warning" :title="sessions.error" style="margin: 0 16px 8px" />

    <div ref="scroller" class="dq-mobile-scroll hub-stream">
      <template v-for="item in sessions.timeline" :key="item.key">
        <DqMessageBubble v-if="item.kind === 'msg'" :variant="item.variant">
          {{ item.text }}
        </DqMessageBubble>

        <ThinkingBlock
          v-else-if="item.kind === 'thinking'"
          :text="item.text"
          :seq="item.seq"
          :expanded="isThinkingExpanded(item.seq)"
          :running="item.running"
          @toggle="toggleThinking"
        />

        <ToolGroupBlock v-else-if="item.kind === 'tool_group'" :cards="item.cards" />

        <PermissionAskBlock
          v-else-if="item.kind === 'approval'"
          :payload="item.payload"
          :decided="item.decided"
          :show-actions="false"
        />

        <!-- ask cards live in PendingDecisions above the composer -->
      </template>
    </div>

    <PendingDecisions
      :permissions="sessions.pendingPermissions"
      :asks="sessions.pendingAsks"
      :deciding-ids="sessions.deciding"
      :ask-drafts="askDrafts"
      @update:ask-drafts="askDrafts = $event"
      @decide="onDecide"
      @resolve="onResolve"
    />

    <form class="dq-mobile-composer" @submit.prevent="send">
      <DqInput
        v-model="draft"
        type="textarea"
        size="lg"
        rows="1"
        placeholder="发给 Agent…"
        enterkeyhint="send"
      />
      <DqButton type="primary" size="lg" :loading="sessions.busy" :disabled="!draft.trim()" @click="send">
        <Send :size="18" />
        发送
      </DqButton>
    </form>
  </section>
</template>
