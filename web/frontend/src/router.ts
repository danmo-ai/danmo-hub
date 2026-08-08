import { createRouter, createWebHashHistory } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import PairView from '@/views/PairView.vue'
import SessionsView from '@/views/SessionsView.vue'
import ChatView from '@/views/ChatView.vue'

export const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    { path: '/', redirect: '/sessions' },
    { path: '/pair', name: 'pair', component: PairView },
    { path: '/sessions', name: 'sessions', component: SessionsView },
    { path: '/s/:id', name: 'chat', component: ChatView, props: true },
  ],
})

router.beforeEach((to) => {
  const auth = useAuthStore()
  if (to.name !== 'pair' && !auth.paired) return { name: 'pair' }
  if (to.name === 'pair' && auth.paired) return { name: 'sessions' }
  return true
})
