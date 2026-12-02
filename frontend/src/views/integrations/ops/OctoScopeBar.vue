<template>
  <div class="ops-scope-bar">
    <t-select
      v-model="opsScope.channelId"
      size="small"
      filterable
      clearable
      class="scope-select sm"
      placeholder="全部 Octo Bot"
      :options="botOptions"
      @change="emit('change')"
    />
    <t-select
      v-model="opsScope.sourceValue"
      size="small"
      filterable
      clearable
      class="scope-select"
      placeholder="全部授权来源"
      :options="sourceOptions"
      @change="emit('change')"
    />
    <t-tag
      v-if="lockedKbName"
      size="medium"
      theme="primary"
      variant="light"
      class="lock-chip"
      title="从知识库入口进入时固定为当前知识库"
    >
      固定知识库：{{ lockedKbName }}
    </t-tag>
    <t-select
      v-else
      v-model="opsScope.kbId"
      size="small"
      filterable
      clearable
      class="scope-select"
      placeholder="全部产品知识库"
      :options="kbOptions"
      @change="emit('change')"
    />
    <div class="scope-days" role="group" aria-label="统计时间窗">
      <button
        v-for="opt in dayOpts"
        :key="opt.v"
        type="button"
        class="day-btn"
        :aria-pressed="opsScope.days === opt.v"
        @click="pickDays(opt.v)"
      >
        {{ opt.label }}
      </button>
    </div>
    <span v-if="opsScope.days === 0" class="scope-dates">
      <input v-model="opsScope.customFrom" type="date" class="date-in" aria-label="起始日期" @change="onDateChange" />
      <span class="mini">至</span>
      <input v-model="opsScope.customTo" type="date" class="date-in" aria-label="结束日期" @change="onDateChange" />
    </span>
    <t-input
      v-model="opsScope.keyword"
      size="small"
      clearable
      class="scope-search"
      placeholder="搜索问法、标题、群/子区或成员昵称..."
      @enter="emit('change')"
      @clear="emit('change')"
    />
    <t-button v-if="hasFilters" variant="text" size="small" @click="clearAll">重置</t-button>

    <button
      v-if="coverage"
      type="button"
      class="coverage-badge"
      :class="{ warn: coverage.truncated || coveragePct < 70 }"
      title="查看样本读取上限、AI 复核覆盖率与历史证据边界"
      @click="coverageOpen = true"
    >
      <span class="cov-dot" />
      <span>
        样本 {{ coverage.sampleSize }} 条 · AI 已析 {{ coveragePct }}%{{ coverage.truncated ? ' · 触及上限' : '' }}
      </span>
    </button>
    <span v-else-if="summaryText" class="scope-meta">{{ summaryText }}</span>

    <t-dialog
      v-model:visible="coverageOpen"
      header="样本覆盖率与历史证据边界说明"
      :footer="false"
      width="560px"
    >
      <dl v-if="coverage" class="cov-facts">
        <dt>当前统计窗口</dt>
        <dd>{{ opsScope.days ? `近 ${opsScope.days} 天（同范围等长窗口对比）` : `${opsScope.customFrom} 至 ${opsScope.customTo}（北京时间）` }}</dd>
        <dt>读取样本数</dt>
        <dd>
          <b>{{ coverage.sampleSize }}</b> 条文字问答（候选读取上限 12,000 条）
          <t-tag v-if="coverage.truncated" size="small" theme="warning" variant="light">已触及上限，建议缩小范围</t-tag>
          <t-tag v-else size="small" theme="success" variant="light">当前窗口完整覆盖</t-tag>
        </dd>
        <dt>AI 复核覆盖</dt>
        <dd>已完成后台或按需 AI 复核 <b>{{ coverage.analyzedCount }}</b> 条（覆盖率 <b>{{ coveragePct }}%</b>）</dd>
        <dt>私聊与历史边界</dt>
        <dd>
          私聊样本按 <code>dm:</code> 独立隔离分组，仅工作区管理员可见且不跨范围混并；历史未留存结构化引用或原消息 ID 的记录如实标示，不以零命中推定知识缺失。
        </dd>
      </dl>
    </t-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { MessagePlugin } from 'tdesign-vue-next'
import type { OctoScope } from '@/api/octo'
import { opsScope, resetOpsScope } from './useOctoOpsScope'

const props = defineProps<{
  scopes: OctoScope[]
  kbs: Array<{ id: string; name: string }>
  bots: Array<{ id: string; name: string }>
  summaryText?: string
  coverage?: { sampleSize: number; analyzedCount: number; truncated: boolean } | null
}>()
const emit = defineEmits<{ change: [] }>()
const coverageOpen = ref(false)

const dayOpts = [
  { v: 7, label: '近 7 天' },
  { v: 14, label: '近 14 天' },
  { v: 30, label: '近 30 天' },
  { v: 0, label: '自定义' },
]

const lockedKbName = computed(() => {
  if (!opsScope.lockedKbId) return ''
  return props.kbs.find((k) => k.id === opsScope.lockedKbId)?.name || opsScope.lockedKbId
})

const sourceOptions = computed(() => [
  {
    group: '按会话类型',
    children: [
      { label: '全部主群', value: 'type:group' },
      { label: '全部继承子区', value: 'type:subarea' },
      { label: '全部私聊（独立隔离）', value: 'type:dm' },
    ],
  },
  {
    group: '已核验群 / 子区',
    children: props.scopes.map((sc) => ({
      label: sc.subarea_id ? `子区 · ${sc.display_name}` : `主群 · ${sc.display_name}`,
      value: `scope:${sc.id}`,
    })),
  },
])

const kbOptions = computed(() =>
  props.kbs.filter((k) => !k.name.startsWith('__')).map((k) => ({ label: k.name, value: k.id })),
)

const botOptions = computed(() => props.bots.map((b) => ({ label: b.name || b.id, value: b.id })))

const hasFilters = computed(() =>
  Boolean(
    opsScope.keyword ||
      opsScope.sourceValue ||
      (!opsScope.lockedKbId && opsScope.kbId) ||
      opsScope.channelId ||
      opsScope.days !== 14,
  ),
)

const coveragePct = computed(() => {
  if (!props.coverage || !props.coverage.sampleSize) return 100
  return Math.min(100, Math.round((props.coverage.analyzedCount / props.coverage.sampleSize) * 100))
})

function pickDays(v: number) {
  opsScope.days = v
  emit('change')
}

function onDateChange() {
  if (opsScope.customFrom && opsScope.customTo && opsScope.customFrom > opsScope.customTo) {
    MessagePlugin.warning('结束日期早于开始日期，查询时将自动按先后顺序对齐')
  }
  emit('change')
}

function clearAll() {
  resetOpsScope()
  emit('change')
}
</script>

<style scoped lang="less">
.ops-scope-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  padding: 8px 20px;
  background: var(--td-bg-color-container);
  border-bottom: 1px solid var(--td-component-border);
}
.scope-search { width: 210px; }
.scope-select { width: 170px; }
.scope-select.sm { width: 140px; }
.lock-chip { flex: 0 0 auto; }
.scope-days {
  display: inline-flex;
  padding: 2px;
  border-radius: var(--app-radius-sm);
  background: var(--td-bg-color-secondarycontainer);
  border: 1px solid var(--td-component-border);
}
.day-btn {
  height: 24px;
  padding: 0 9px;
  border: 0;
  border-radius: var(--app-radius-xs);
  background: transparent;
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-sm);
  cursor: pointer;
}
.day-btn[aria-pressed='true'] {
  background: var(--td-bg-color-container);
  color: var(--td-brand-color);
  font-weight: 600;
}
.scope-dates { display: inline-flex; align-items: center; gap: 4px; }
.date-in {
  height: 28px;
  padding: 0 6px;
  border: 1px solid var(--td-border-level-2-color);
  border-radius: var(--app-radius-sm);
  background: var(--td-bg-color-container);
  color: var(--td-text-color-primary);
  font-size: var(--app-text-sm);
}
.coverage-badge {
  margin-left: auto;
  display: inline-flex;
  align-items: center;
  gap: 7px;
  height: 28px;
  padding: 0 10px;
  border: 1px solid var(--td-component-border);
  border-radius: var(--app-radius-sm);
  background: var(--td-bg-color-secondarycontainer);
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-sm);
  cursor: pointer;
}
.coverage-badge:hover {
  border-color: var(--td-brand-color);
  color: var(--td-brand-color);
}
.cov-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--td-success-color);
}
.coverage-badge.warn .cov-dot { background: var(--td-warning-color); }
.scope-meta { margin-left: auto; font-size: var(--app-text-sm); color: var(--td-text-color-placeholder); }
.mini { font-size: var(--app-text-sm); color: var(--td-text-color-placeholder); }
.cov-facts {
  display: grid;
  grid-template-columns: 112px minmax(0, 1fr);
  gap: 10px 14px;
  margin: 0;
  font-size: var(--app-text-md);
}
.cov-facts dt { color: var(--td-text-color-secondary); }
.cov-facts dd { margin: 0; line-height: 1.65; }
</style>
