/// <reference types="vite/client" />

declare module '*.vue' {
  import type { DefineComponent } from 'vue'
  const component: DefineComponent<object, object, unknown>
  export default component
}

declare module '@danqing/dq-ui/style.css'
declare module '@danqing/dq-shell/style.css'
declare module '@danqing/dq-tokens/*.css'
