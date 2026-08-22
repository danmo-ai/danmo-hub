<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ArrowLeft, Unplug } from '@danqing/dq-shell'
import { useAuthStore } from '@/stores/auth'
import { useProjectsStore } from '@/stores/projects'
import { sessionDisplayTitle, useSessionsStore } from '@/stores/sessions'
import InstallHint from '@/components/InstallHint.vue'

const props = defineProps<{ projectId: string }>()
const auth = useAuthStore()
const projects = useProjectsStore()
const sessions = useSessionsStore()
const router = useRouter()
const loading = ref(true)

const projectTitle = computed(
  () => projects.selected?.name || projects.projects.find((p) => p.id === props.projectId)?.name || props.projectId,
)

onMounted(async () => {
  loading.value = true
  projects.select(props.projectId)
  try {
    if (!projects.projects.length) await projects.loadProjects()
    await sessions.loadSessions(props.projectId)
  } catch {
    /* error on store */
  } finally {
    loading.value = false
  }
})

function unlink() {
  sessions.leaveSession()
  projects.select(null)
  auth.clear()
  void router.replace({ name: 'pair' })
}

function back() {
  void router.push({ name: 'projects' })
}

function open(id: string) {
  void router.push({ name: 'chat', params: { id } })
}
</script>

<template>
  <section class="dq-mobile-page">
    <DqAppBar
      :title="projectTitle"
      :subtitle="sessions.offline ? 'PC 离线' : '选择会话'"
    >
      <template #leading>
        <DqIconButton label="返回项目" @click="back">
          <ArrowLeft :size="18" />
        </DqIconButton>
      </template>
      <template #trailing>
        <DqIconButton label="解除配对" @click="unlink">
          <Unplug :size="18" />
        </DqIconButton>
      </template>
    </DqAppBar>

    <InstallHint />

    <DqAlert v-if="sessions.error" type="warning" :title="sessions.error" style="margin-top: 8px" />

    <div v-if="loading" class="hub-meta" style="margin-top: 24px">加载中…</div>

    <DqEmpty v-else-if="!sessions.sessions.length" description="该项目暂无会话。在 PC 上创建后，这里会同步出现。" />

    <div v-else class="hub-session-list">
      <button
        v-for="s in sessions.sessions"
        :key="s.id"
        type="button"
        class="dq-list-tile dq-hoverable dq-pressable"
        @click="open(s.id)"
      >
        <span class="dq-list-tile__title">{{ sessionDisplayTitle(s) }}</span>
        <span class="dq-list-tile__meta">{{ s.status || 'idle' }}</span>
      </button>
    </div>
  </section>
</template>
