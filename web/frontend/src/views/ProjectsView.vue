<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { FolderChecked, Unplug } from '@danqing/dq-shell'
import { useAuthStore } from '@/stores/auth'
import { useProjectsStore } from '@/stores/projects'
import { useSessionsStore } from '@/stores/sessions'
import InstallHint from '@/components/InstallHint.vue'

const auth = useAuthStore()
const projects = useProjectsStore()
const sessions = useSessionsStore()
const router = useRouter()
const loading = ref(true)

onMounted(async () => {
  loading.value = true
  try {
    await projects.loadProjects()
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

function open(id: string) {
  projects.select(id)
  void router.push({ name: 'sessions', params: { projectId: id } })
}
</script>

<template>
  <section class="dq-mobile-page">
    <DqAppBar title="项目" :subtitle="projects.offline ? 'PC 离线' : `设备 ${auth.deviceId || '—'}`">
      <template #trailing>
        <DqIconButton label="解除配对" @click="unlink">
          <Unplug :size="18" />
        </DqIconButton>
      </template>
    </DqAppBar>

    <InstallHint />

    <DqAlert v-if="projects.error" type="warning" :title="projects.error" style="margin-top: 8px" />

    <div v-if="loading" class="hub-meta" style="margin-top: 24px">加载中…</div>

    <DqEmpty v-else-if="!projects.sorted.length" description="暂无项目。在 PC 上创建后，这里会同步出现。" />

    <div v-else class="hub-session-list">
      <button
        v-for="p in projects.sorted"
        :key="p.id"
        type="button"
        class="dq-list-tile dq-hoverable dq-pressable"
        @click="open(p.id)"
      >
        <span class="hub-tile-row">
          <FolderChecked :size="18" class="hub-tile-icon" />
          <span class="hub-tile-text">
            <span class="dq-list-tile__title">{{ p.name || p.id }}</span>
            <span class="dq-list-tile__meta">{{ p.directory || p.id }}</span>
          </span>
        </span>
      </button>
    </div>
  </section>
</template>
