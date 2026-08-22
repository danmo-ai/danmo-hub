<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import PermissionAskBlock from '@/components/PermissionAskBlock.vue'
import type { TimelineItem } from '@/lib/streamTimeline'

const props = defineProps<{
  permissions: Extract<TimelineItem, { kind: 'approval' }>[]
  asks: Extract<TimelineItem, { kind: 'ask' }>[]
  decidingIds: Set<string>
  askDrafts: Record<string, string>
  maxVisible?: number
}>()

const emit = defineEmits<{
  decide: [id: string, decision: 'allow' | 'deny', scope: 'once' | 'session']
  resolve: [id: string, answer: string]
  'update:askDrafts': [next: Record<string, string>]
}>()

const collapsedMax = computed(() => Math.max(1, props.maxVisible ?? 2))
const expanded = ref(false)

const pendingPermissions = computed(() => props.permissions.filter((p) => !p.decided))
const items = computed(() => {
  const out: Array<
    | { kind: 'permission'; item: Extract<TimelineItem, { kind: 'approval' }>; seq: number }
    | { kind: 'ask'; item: Extract<TimelineItem, { kind: 'ask' }>; seq: number }
  > = []
  for (const p of pendingPermissions.value) out.push({ kind: 'permission', item: p, seq: p.seq })
  for (const a of props.asks) out.push({ kind: 'ask', item: a, seq: a.seq })
  out.sort((a, b) => a.seq - b.seq)
  return out
})

watch(
  () => items.value.length,
  (n) => {
    if (n <= collapsedMax.value) expanded.value = false
  },
)

const visible = computed(() =>
  expanded.value ? items.value : items.value.slice(0, collapsedMax.value),
)
const hiddenCount = computed(() =>
  expanded.value ? 0 : Math.max(0, items.value.length - collapsedMax.value),
)
const empty = computed(() => items.value.length === 0)
const onlyAsks = computed(() => props.asks.length > 0 && pendingPermissions.value.length === 0)

function setAskDraft(id: string, value: string) {
  emit('update:askDrafts', { ...props.askDrafts, [id]: value })
}
</script>

<template>
  <div
    v-if="!empty"
    class="composer-decisions"
    :class="{ 'is-ask-only': onlyAsks }"
    role="region"
    aria-label="待处理"
  >
    <div class="composer-decisions__head">
      <span class="composer-decisions__mark" aria-hidden="true" />
      <span class="composer-decisions__title">{{ onlyAsks ? '需要你回答' : '待处理' }}</span>
      <span class="composer-decisions__count">{{ items.length }}</span>
    </div>

    <div class="composer-decisions__list">
      <template v-for="entry in visible" :key="entry.kind + '-' + entry.item.key">
        <PermissionAskBlock
          v-if="entry.kind === 'permission'"
          :payload="entry.item.payload"
          :decided="entry.item.decided"
          :deciding="decidingIds.has(entry.item.id)"
          :show-actions="true"
          @decide="emit('decide', entry.item.id, $event.decision, $event.scope)"
        />
        <DqActionCard v-else title="需要回答" :description="entry.item.question">
          <DqInput
            :model-value="askDrafts[entry.item.id] || ''"
            type="textarea"
            size="lg"
            rows="2"
            placeholder="你的回答"
            @update:model-value="setAskDraft(entry.item.id, String($event ?? ''))"
          />
          <template #actions>
            <DqButton
              type="primary"
              size="lg"
              :disabled="!(askDrafts[entry.item.id] || '').trim()"
              @click="emit('resolve', entry.item.id, (askDrafts[entry.item.id] || '').trim())"
            >
              提交
            </DqButton>
          </template>
        </DqActionCard>
      </template>
    </div>

    <button
      v-if="hiddenCount > 0"
      type="button"
      class="composer-decisions__more"
      @click="expanded = true"
    >
      显示全部（还有 {{ hiddenCount }}）
    </button>
    <button
      v-else-if="expanded && items.length > collapsedMax"
      type="button"
      class="composer-decisions__more"
      @click="expanded = false"
    >
      收起
    </button>
  </div>
</template>

<style scoped>
.composer-decisions {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin: 0 12px 8px;
  padding: 12px 14px 12px 16px;
  border-radius: 12px;
  border: 1px solid color-mix(in srgb, var(--dq-warning, #d97706) 28%, transparent);
  background: color-mix(in srgb, var(--dq-warning, #d97706) 7%, var(--dq-bg-elevated, var(--dq-bg-base)));
  overflow: hidden;
}

.composer-decisions.is-ask-only {
  border-color: color-mix(in srgb, var(--dq-accent) 36%, transparent);
  background: color-mix(in srgb, var(--dq-accent) 8%, var(--dq-bg-elevated, var(--dq-bg-base)));
}

.composer-decisions::before {
  content: '';
  position: absolute;
  left: 0;
  top: 0;
  bottom: 0;
  width: 3px;
  background: var(--dq-warning, #d97706);
}

.composer-decisions.is-ask-only::before {
  background: var(--dq-accent);
}

.composer-decisions__head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.composer-decisions__mark {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  flex-shrink: 0;
  background: var(--dq-warning, #d97706);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--dq-warning, #d97706) 22%, transparent);
}

.composer-decisions.is-ask-only .composer-decisions__mark {
  background: var(--dq-accent);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--dq-accent) 22%, transparent);
}

.composer-decisions__title {
  font-size: var(--dq-font-size-body);
  font-weight: 650;
  color: var(--dq-label-primary);
}

.composer-decisions__count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 20px;
  height: 20px;
  padding: 0 6px;
  border-radius: 999px;
  font-size: var(--dq-font-size-caption);
  font-weight: 700;
  color: var(--dq-warning, #d97706);
  background: color-mix(in srgb, var(--dq-warning, #d97706) 16%, transparent);
}

.composer-decisions.is-ask-only .composer-decisions__count {
  color: var(--dq-accent);
  background: color-mix(in srgb, var(--dq-accent) 16%, transparent);
}

.composer-decisions__list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.composer-decisions__more {
  margin: 0;
  align-self: flex-start;
  border: 0;
  padding: 0;
  background: transparent;
  font-size: var(--dq-font-size-caption);
  font-weight: 500;
  color: var(--dq-accent);
  cursor: pointer;
}
</style>
