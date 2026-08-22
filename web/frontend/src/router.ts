import { createRouter, createWebHashHistory } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { useProjectsStore } from '@/stores/projects'
import PairView from '@/views/PairView.vue'
import ProjectsView from '@/views/ProjectsView.vue'
import SessionsView from '@/views/SessionsView.vue'
import ChatView from '@/views/ChatView.vue'

export const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    { path: '/', redirect: '/projects' },
    { path: '/pair', name: 'pair', component: PairView },
    { path: '/projects', name: 'projects', component: ProjectsView },
    {
      path: '/projects/:projectId',
      name: 'sessions',
      component: SessionsView,
      props: true,
    },
    { path: '/sessions', redirect: '/projects' },
    { path: '/s/:id', name: 'chat', component: ChatView, props: true },
  ],
})

router.beforeEach((to) => {
  const auth = useAuthStore()
  if (to.name !== 'pair' && !auth.paired) return { name: 'pair' }
  if (to.name === 'pair' && auth.paired) {
    const projects = useProjectsStore()
    if (projects.selectedId) {
      return { name: 'sessions', params: { projectId: projects.selectedId } }
    }
    return { name: 'projects' }
  }
  return true
})
