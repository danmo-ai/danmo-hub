<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Unplug } from '@danqing/dq-shell'
import { useAuthStore } from '@/stores/auth'
import { useSessionsStore } from '@/stores/sessions'

const auth = useAuthStore()
const sessions = useSessionsStore()
const router = useRouter()
const loading = ref(true)

onMounted(async () => {
  loading.value = true
  try {
    await sessions.loadSessions()
  } catch {
    /* error on store */
  } finally {
    loading.value = false
  }
})

function unlink() {
  sessions.leaveSession()
  auth.clear()
  void router.replace({ name: 'pair' })
}

function open(id: string) {
  void router.push({ name: 'chat', params: { id } })
}
</script>

<template>
  <section class="dq-mobile-page">
    <DqAppBar title="会话" :subtitle="sessions.offline ? 'PC 离线' : `设备 ${auth.deviceId || '—'}`">
      <template #trailing>
        <DqIconButton label="解除配对" @click="unlink">
          <Unplug :size="18" />
        </DqIconButton>
      </template>
    </DqAppBar>

    <DqAlert v-if="sessions.error" type="warning" :title="sessions.error" style="margin-top: 8px" />

    <div v-if="loading" class="hub-meta" style="margin-top: 24px">加载中…</div>

    <DqEmpty v-else-if="!sessions.sessions.length" description="暂无会话。在 PC 上创建后，这里会同步出现。" />

    <div v-else class="hub-session-list">
      <button
        v-for="s in sessions.sessions"
        :key="s.id"
        type="button"
        class="dq-list-tile dq-hoverable dq-pressable"
        @click="open(s.id)"
      >
        <span class="dq-list-tile__title">{{ s.title || s.id }}</span>
        <span class="dq-list-tile__meta">{{ s.status || 'idle' }} · {{ s.id }}</span>
      </button>
    </div>
  </section>
</template>
