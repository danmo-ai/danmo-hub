<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import InstallHint from '@/components/InstallHint.vue'

const auth = useAuthStore()
const router = useRouter()
const code = ref('')
const error = ref('')
const loading = ref(false)

async function onSubmit() {
  error.value = ''
  loading.value = true
  try {
    await auth.pair(code.value)
    await router.replace({ name: 'projects' })
  } catch (e) {
    error.value = e instanceof Error ? e.message : '配对失败'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <section class="dq-mobile-page">
    <div class="dq-mobile-brand">
      <h1 class="dq-mobile-brand__title">Danmo</h1>
      <p class="dq-mobile-brand__lead">
        在手机浏览器打开 Hub，输入 PC 上的配对码，远程共享同一会话事件流。
      </p>
    </div>

    <InstallHint />

    <form class="hub-pair-form" @submit.prevent="onSubmit">
      <label for="pair-code">配对码</label>
      <DqInput
        id="pair-code"
        v-model="code"
        size="lg"
        maxlength="16"
        placeholder="ABCD1234"
        autocomplete="one-time-code"
        inputmode="text"
        autofocus
      />
      <DqButton type="primary" size="lg" :loading="loading" @click="onSubmit">连接</DqButton>
      <DqAlert v-if="error" type="error" :title="error" />
    </form>
  </section>
</template>
