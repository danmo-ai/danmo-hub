<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref } from 'vue'

const STORAGE_KEY = 'danmo.hub.installHintDismissed'

const dismissed = ref(false)
const deferredPrompt = ref<BeforeInstallPromptEvent | null>(null)
const installed = ref(false)

interface BeforeInstallPromptEvent extends Event {
  prompt: () => Promise<void>
  userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>
}

const isStandalone = computed(() => {
  if (typeof window === 'undefined') return true
  const mq = window.matchMedia('(display-mode: standalone)').matches
  const ios = 'standalone' in navigator && Boolean((navigator as Navigator & { standalone?: boolean }).standalone)
  return mq || ios
})

const isIOS = computed(() => {
  if (typeof navigator === 'undefined') return false
  return /iphone|ipad|ipod/i.test(navigator.userAgent)
})

const visible = computed(() => !installed.value && !isStandalone.value && !dismissed.value)

function dismiss() {
  dismissed.value = true
  try {
    localStorage.setItem(STORAGE_KEY, '1')
  } catch {
    /* ignore */
  }
}

async function install() {
  const ev = deferredPrompt.value
  if (!ev) return
  await ev.prompt()
  deferredPrompt.value = null
  const choice = await ev.userChoice
  if (choice.outcome === 'accepted') {
    installed.value = true
    dismiss()
  }
}

function onBeforeInstall(e: Event) {
  e.preventDefault()
  deferredPrompt.value = e as BeforeInstallPromptEvent
}

function onInstalled() {
  installed.value = true
  deferredPrompt.value = null
}

onMounted(() => {
  try {
    dismissed.value = localStorage.getItem(STORAGE_KEY) === '1'
  } catch {
    /* ignore */
  }
  window.addEventListener('beforeinstallprompt', onBeforeInstall)
  window.addEventListener('appinstalled', onInstalled)
})

onBeforeUnmount(() => {
  window.removeEventListener('beforeinstallprompt', onBeforeInstall)
  window.removeEventListener('appinstalled', onInstalled)
})
</script>

<template>
  <div v-if="visible" class="hub-install">
    <div class="hub-install__body">
      <p class="hub-install__title">添加到桌面</p>
      <p class="hub-install__desc">
        <template v-if="deferredPrompt">安装后可像 App 一样从主屏幕打开。</template>
        <template v-else-if="isIOS">点底部分享按钮，再选「添加到主屏幕」。</template>
        <template v-else>用浏览器菜单「添加到主屏幕 / 安装应用」。</template>
      </p>
    </div>
    <div class="hub-install__actions">
      <DqButton v-if="deferredPrompt" type="primary" size="sm" @click="install">安装</DqButton>
      <DqButton type="text" size="sm" @click="dismiss">关闭</DqButton>
    </div>
  </div>
</template>
