import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { api } from '@/api/client'

export interface Project {
  id: string
  name: string
  directory?: string
  createdAt?: string
  updatedAt?: string
}

const SELECTED_KEY = 'danmo.hub.selectedProject'

function loadSelectedId(): string | null {
  try {
    return localStorage.getItem(SELECTED_KEY)
  } catch {
    return null
  }
}

export const useProjectsStore = defineStore('projects', () => {
  const projects = ref<Project[]>([])
  const selectedId = ref<string | null>(loadSelectedId())
  const offline = ref(false)
  const error = ref('')
  const loading = ref(false)

  const selected = computed(() => projects.value.find((p) => p.id === selectedId.value) || null)

  const sorted = computed(() =>
    [...projects.value].sort((a, b) => a.name.localeCompare(b.name, 'zh-CN')),
  )

  function select(id: string | null) {
    selectedId.value = id
    try {
      if (id) localStorage.setItem(SELECTED_KEY, id)
      else localStorage.removeItem(SELECTED_KEY)
    } catch {
      /* ignore */
    }
  }

  async function loadProjects() {
    loading.value = true
    try {
      const list = await api<Project[]>('/api/v1/projects')
      projects.value = Array.isArray(list) ? list : []
      offline.value = false
      error.value = ''
      if (selectedId.value && !projects.value.some((p) => p.id === selectedId.value)) {
        select(null)
      }
    } catch (e) {
      const err = e as { status?: number; message?: string }
      offline.value = err.status === 503
      error.value = err.message || '加载项目失败'
      throw e
    } finally {
      loading.value = false
    }
  }

  return {
    projects,
    sorted,
    selectedId,
    selected,
    offline,
    error,
    loading,
    select,
    loadProjects,
  }
})
