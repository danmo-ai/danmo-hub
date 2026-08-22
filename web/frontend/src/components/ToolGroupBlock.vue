<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { ToolCard } from '@/lib/streamTimeline'
import { toolGroupNameSummary } from '@/lib/streamTimeline'

const props = defineProps<{
  cards: ToolCard[]
}>()

const expandOverride = ref<boolean | null>(null)
const cardExpanded = ref(new Set<number>())

const hasRunning = computed(() =>
  props.cards.some((c) => c.status === 'running' || c.status === 'pending'),
)
const errorCount = computed(() => props.cards.filter((c) => c.status === 'error').length)
const runningCount = computed(
  () => props.cards.filter((c) => c.status === 'running' || c.status === 'pending').length,
)

const expanded = computed(() => {
  if (expandOverride.value !== null) return expandOverride.value
  return hasRunning.value
})

const nameSummary = computed(() => toolGroupNameSummary(props.cards))

const statusHint = computed(() => {
  if (runningCount.value > 0) return `${runningCount.value} 运行中`
  if (errorCount.value > 0) return `${errorCount.value} 失败`
  return ''
})

watch(
  () => props.cards.map((c) => `${c.callId}:${c.status}`).join('|'),
  () => {
    // Keep in-flight cards open by default.
    for (const c of props.cards) {
      if (c.status === 'running' || c.status === 'pending') cardExpanded.value.add(c.seq)
    }
    cardExpanded.value = new Set(cardExpanded.value)
  },
  { immediate: true },
)

function toggle() {
  expandOverride.value = !expanded.value
}

function toggleCard(seq: number) {
  if (cardExpanded.value.has(seq)) cardExpanded.value.delete(seq)
  else cardExpanded.value.add(seq)
  cardExpanded.value = new Set(cardExpanded.value)
}

function isCardExpanded(seq: number) {
  return cardExpanded.value.has(seq)
}

function truncate(s: string, max = 100): string {
  if (s.length <= max) return s
  return s.slice(0, max) + '…'
}

function statusLabel(card: ToolCard): string {
  if (card.status === 'running') return '执行中'
  if (card.status === 'pending') return '待执行'
  if (card.status === 'cancelled') return '已取消'
  if (card.status === 'error') return '失败'
  if (card.status === 'completed') return '完成'
  return ''
}

function summary(card: ToolCard): string {
  if (card.description) return truncate(card.description, 80)
  if (card.inputStr) return truncate(card.inputStr.replace(/\s+/g, ' '), 80)
  return ''
}

function preview(card: ToolCard): string {
  if (card.error) return truncate(card.error, 100)
  if (card.status === 'completed' && !isCardExpanded(card.seq)) return ''
  if (card.output) return truncate(card.output, 100)
  return ''
}
</script>

<template>
  <div
    class="tool-group"
    :class="{
      'is-expanded': expanded,
      'is-running': hasRunning,
      'is-error': errorCount > 0 && !hasRunning,
    }"
  >
    <button type="button" class="tool-group__header" :title="nameSummary" @click="toggle">
      <span class="tool-group__dot" aria-hidden="true" />
      <span class="tool-group__label">
        <span v-if="nameSummary" class="tool-group__names">{{ nameSummary }}</span>
        <span v-if="statusHint" class="tool-group__hint">{{ statusHint }}</span>
      </span>
      <span class="tool-group__trail">
        <svg
          class="tool-group__chevron"
          :class="{ 'is-open': expanded }"
          viewBox="0 0 24 24"
          width="12"
          height="12"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <polyline points="6 9 12 15 18 9" />
        </svg>
      </span>
    </button>

    <div v-show="expanded" class="tool-group__body">
      <DqToolCard
        v-for="card in cards"
        :key="card.seq"
        :name="card.name || 'tool'"
        :status="card.status"
        :summary="summary(card)"
        :preview="preview(card)"
        :expanded="isCardExpanded(card.seq)"
        :status-label="statusLabel(card)"
        @toggle="toggleCard(card.seq)"
      >
        <div v-if="card.inputStr" class="dq-tool-card__section">
          <span class="dq-tool-card__section-label">输入</span>
          <pre class="dq-code-block">{{ card.inputStr }}</pre>
        </div>
        <div v-if="card.output" class="dq-tool-card__section">
          <span class="dq-tool-card__section-label">输出</span>
          <pre class="dq-code-block">{{ card.output }}</pre>
        </div>
        <div v-if="card.error" class="dq-tool-card__section dq-tool-card__section--error">
          <span class="dq-tool-card__section-label">错误</span>
          <pre class="dq-code-block">{{ card.error }}</pre>
        </div>
      </DqToolCard>
    </div>
  </div>
</template>

<style scoped>
.tool-group {
  border: none;
  background: transparent;
}

.tool-group__header {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  min-height: 22px;
  padding: 0;
  border: none;
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}

.tool-group__dot {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  flex-shrink: 0;
  background: var(--dq-label-quaternary, var(--dq-label-tertiary));
}

.tool-group.is-running .tool-group__dot {
  background: var(--dq-accent);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--dq-accent) 22%, transparent);
  animation: tool-dot-pulse 1.6s ease-in-out infinite;
}

@keyframes tool-dot-pulse {
  0%,
  100% {
    opacity: 1;
  }
  50% {
    opacity: 0.35;
  }
}

.tool-group.is-error .tool-group__dot {
  background: var(--dq-danger);
}

.tool-group__label {
  display: flex;
  align-items: baseline;
  gap: 6px;
  min-width: 0;
  flex: 0 1 auto;
  max-width: calc(100% - 20px);
}

.tool-group__names {
  flex: 0 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: var(--dq-font-size-caption);
  font-weight: 500;
  color: var(--dq-label-quaternary, var(--dq-label-tertiary));
}

.tool-group.is-running .tool-group__names,
.tool-group.is-error .tool-group__names,
.tool-group.is-expanded .tool-group__names {
  color: var(--dq-label-secondary);
  font-weight: 600;
}

.tool-group__hint {
  flex-shrink: 0;
  font-size: var(--dq-font-size-caption);
  color: var(--dq-label-quaternary, var(--dq-label-tertiary));
  font-weight: 500;
}

.tool-group.is-running .tool-group__hint {
  color: var(--dq-accent);
}

.tool-group.is-error .tool-group__hint {
  color: var(--dq-danger);
}

.tool-group__trail {
  display: inline-flex;
  align-items: center;
  flex-shrink: 0;
}

.tool-group__chevron {
  color: var(--dq-label-quaternary, var(--dq-label-tertiary));
  transition: transform 0.15s ease;
}

.tool-group__chevron.is-open {
  transform: rotate(180deg);
}

.tool-group__body {
  display: flex;
  flex-direction: column;
  gap: 1px;
  margin: 2px 0 4px;
  padding: 2px 0 2px 11px;
  border-left: 1px solid color-mix(in srgb, var(--dq-label-primary) 7%, transparent);
}

.tool-group__body :deep(.dq-tool-card),
.tool-group__body :deep(.dq-tool-card.is-running),
.tool-group__body :deep(.dq-tool-card.is-error) {
  border: none !important;
  background: transparent;
  border-radius: 0;
  box-shadow: none;
}

.tool-group__body :deep(.dq-tool-card__header) {
  min-height: 22px;
  padding: 1px 0;
}

.tool-group__body :deep(.dq-tool-card__name),
.tool-group__body :deep(.dq-tool-card__summary),
.tool-group__body :deep(.dq-tool-card__preview) {
  font-size: var(--dq-font-size-caption);
  color: var(--dq-label-quaternary, var(--dq-label-tertiary));
}

.tool-group__body :deep(.dq-tool-card__body) {
  border-top: none;
  padding: 4px 0 8px;
}

.dq-code-block {
  margin: 0;
  white-space: pre-wrap;
  word-break: break-word;
  font-size: var(--dq-font-size-caption);
  color: var(--dq-label-secondary);
}
</style>
