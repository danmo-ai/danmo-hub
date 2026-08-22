import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { registerDqIcons } from '@danqing/dq-shell'
import App from './App.vue'
import { router } from './router'
import { installDanQingUi } from './plugins/dq-ui'

import '@danqing/dq-tokens/dq-mac-light.css'
import '@danqing/dq-tokens/dq-recipe-light.css'
import '@danqing/dq-tokens/dq-glass.css'
import '@danqing/dq-tokens/dq-agent.css'
import '@danqing/dq-tokens/dq-mobile.css'
import '@danqing/dq-ui/style.css'
import '@danqing/dq-shell/style.css'
import './styles/hub.css'

document.documentElement.classList.add('dq-mac-light', 'dq-mobile')

if ('serviceWorker' in navigator) {
  window.addEventListener('load', () => {
    void navigator.serviceWorker.register('/sw.js').catch(() => {
      /* ignore offline/register failures */
    })
  })
}

const app = createApp(App)
// Linked dq-ui may resolve a second Vue types copy; runtime is deduped via Vite alias.
registerDqIcons(app as never)
app.use(createPinia())
app.use(router)
installDanQingUi(app)
app.mount('#app')
