<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ArrowLeft, Send } from '@danqing/dq-shell'
import { useSessionsStore } from '@/stores/sessions'

const props = defineProps<{ id: string }>()
const sessions = useSessionsStore()
const router = useRouter()
const draft = ref('')
const askDrafts = ref<Record<string, string>>({})
const scroller = ref<HTMLElement | null>(null)

async function boot() {
  try {
    if (!sessions.sessions.length) await sessions.loadSessions()
    await sessions.openSession(props.id)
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
  void router.push({ name: 'sessions' })
}
</script>

<template>
  <section class="dq-mobile-page dq-mobile-page--flush">
    <DqAppBar
      :title="sessions.current?.title || props.id"
      :subtitle="sessions.offline ? 'PC 离线' : '已连接 · 事件流'"
    >
      <template #leading>
        <DqIconButton label="返回" @click="back">
          <ArrowLeft :size="18" />
        </DqIconButton>
      </template>
    </DqAppBar>

    <DqAlert v-if="sessions.error" type="warning" :title="sessions.error" style="margin: 0 16px 8px" />

    <div ref="scroller" class="dq-mobile-scroll">
      <template v-for="item in sessions.timeline" :key="item.key">
        <DqMessageBubble v-if="item.kind === 'msg'" :variant="item.variant">
          {{ item.text }}
        </DqMessageBubble>

        <DqActionCard v-else-if="item.kind === 'approval'" title="需要批准" :description="item.description">
          <template #actions>
            <DqButton type="primary" size="lg" @click="sessions.decide(item.id, true)">允许</DqButton>
            <DqButton type="danger" size="lg" @click="sessions.decide(item.id, false)">拒绝</DqButton>
          </template>
        </DqActionCard>

        <DqActionCard v-else-if="item.kind === 'ask'" title="需要回答" :description="item.question">
          <DqInput
            v-model="askDrafts[item.id]"
            type="textarea"
            size="lg"
            rows="2"
            placeholder="你的回答"
          />
          <template #actions>
            <DqButton
              type="primary"
              size="lg"
              :disabled="!(askDrafts[item.id] || '').trim()"
              @click="sessions.resolveAsk(item.id, (askDrafts[item.id] || '').trim())"
            >
              提交
            </DqButton>
          </template>
        </DqActionCard>
      </template>
    </div>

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
