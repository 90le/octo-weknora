<template>
  <t-drawer
    :visible="visible"
    header="Octo 运营与 AI 后台复核设置"
    size="460px"
    attach="body"
    @close="emit('update:visible', false)"
  >
    <div class="settings-form">
      <t-alert theme="info" :close="false">
        后台 AI 复核现已同时覆盖群/子区与私聊样本，自动跳过人工已处置条目；优先扫描中断、失败与检索异常，再按比例抽检普通答复，并复用规范业务主题进行聚类。
      </t-alert>

      <!-- Live AI Worker Status Dashboard -->
      <section v-if="status" class="status-card">
        <div class="row-between">
          <b>实时运行状态</b>
          <t-tag size="small" variant="light" :theme="status.running_now || status.working > 0 ? 'primary' : 'success'">
            {{ status.running_now || status.working > 0 ? 'AI 扫描运行中' : '空闲就绪' }}
          </t-tag>
        </div>
        <div class="stat-grid">
          <div class="stat-box">
            <small>今日配额已用</small>
            <b>{{ status.today_used }} / {{ status.daily_limit }}</b>
          </div>
          <div class="stat-box">
            <small>排队 / 进行中</small>
            <b>{{ status.queued }} / {{ status.working }}</b>
          </div>
          <div class="stat-box">
            <small>已完成（含私聊）</small>
            <b>{{ status.done }}（私聊 {{ status.dm_reviewed }}）</b>
          </div>
          <div class="stat-box">
            <small>失败待重跑</small>
            <b :class="{ 'err-txt': status.failed > 0 }">{{ status.failed }}</b>
          </div>
        </div>
        <div class="run-bar">
          <t-checkbox v-model="retryFailedOnRun">同时重跑失败样本</t-checkbox>
          <t-button size="small" theme="primary" variant="outline" :loading="runningNow" @click="triggerNow">
            ⚡ 立即运行一轮 AI 复核
          </t-button>
        </div>
      </section>

      <div class="row-between">
        <span>开启后台自动 AI 复核</span>
        <t-switch v-model="form.enabled" />
      </div>
      <label class="fld">
        <span>复核模型（留空沿用当前 Octo Bot 绑定模型）</span>
        <t-select
          v-model="form.model_id"
          :options="modelOptions"
          :loading="loadingModels"
          clearable
          filterable
          placeholder="留空沿用当前 Octo Bot 绑定模型"
        />
        <small v-if="form.model_id && !matchedModel" class="warn-hint">
          当前保存的模型 ID（{{ form.model_id }}）未在可用对话模型列表中，建议重新选择或清空沿用默认。
        </small>
      </label>
      <div class="two-col">
        <label class="fld">
          <span>每批上限（1–100）</span>
          <t-input-number v-model="form.per_run" :min="1" :max="100" theme="normal" />
        </label>
        <label class="fld">
          <span>每日上限（1–10,000 条）</span>
          <t-input-number v-model="form.daily_limit" :min="1" :max="10000" theme="normal" />
        </label>
      </div>
      <label class="fld">
        <span>普通答复抽检比例（%）</span>
        <t-input-number v-model="form.sample_percent" :min="0" :max="100" theme="normal" />
      </label>
    </div>
    <template #footer>
      <t-button variant="outline" @click="emit('update:visible', false)">取消</t-button>
      <t-button theme="primary" :loading="saving" @click="save">保存设置</t-button>
    </template>
  </t-drawer>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { MessagePlugin } from 'tdesign-vue-next'
import { listModels, type ModelConfig } from '@/api/model'
import {
  qualitySettings,
  qualityStatus,
  runQualityNow,
  saveQualitySettings,
  type QualitySettings,
  type QualityStatusView,
} from '@/api/octo-business'

const props = defineProps<{ visible: boolean }>()
const emit = defineEmits<{ 'update:visible': [boolean]; saved: [] }>()

const saving = ref(false)
const runningNow = ref(false)
const retryFailedOnRun = ref(true)
const loadingModels = ref(false)
const models = ref<ModelConfig[]>([])
const status = ref<QualityStatusView | null>(null)
const form = reactive<QualitySettings>({
  enabled: true,
  model_id: '',
  per_run: 8,
  daily_limit: 32,
  sample_percent: 14,
})

const matchedModel = computed(() => models.value.find((m) => m.id === form.model_id))

const modelOptions = computed(() => {
  const opts = models.value
    .filter((m): m is ModelConfig & { id: string } => Boolean(m.id))
    .map((m) => {
      const title = m.display_name || m.name || m.id
      const src = m.source === 'local' ? '本地' : '远端'
      const tag = m.is_default ? `${src} · 默认` : src
      return {
        label: `${title}（${tag}）`,
        value: m.id,
      }
    })
  if (form.model_id && !opts.some((o) => o.value === form.model_id)) {
    opts.unshift({
      label: `历史模型（${form.model_id.slice(0, 8)}… · 已不可用）`,
      value: form.model_id,
    })
  }
  return opts
})

async function refreshDrawer() {
  loadingModels.value = true
  const [cfgRes, modelRes, stRes] = await Promise.allSettled([
    qualitySettings(),
    listModels('KnowledgeQA'),
    qualityStatus(),
  ])
  loadingModels.value = false
  if (cfgRes.status === 'fulfilled' && cfgRes.value.data) {
    Object.assign(form, cfgRes.value.data)
  } else if (cfgRes.status === 'rejected') {
    MessagePlugin.warning('读取后台复核设置失败，展示默认参考值')
  }
  if (modelRes.status === 'fulfilled') {
    models.value = modelRes.value || []
  }
  if (stRes.status === 'fulfilled' && stRes.value.data) {
    status.value = stRes.value.data
  }
}

watch(
  () => props.visible,
  (open) => {
    if (open) void refreshDrawer()
  },
)

async function triggerNow() {
  runningNow.value = true
  try {
    const res = await runQualityNow(retryFailedOnRun.value)
    status.value = res.data.status
    const msg = res.data.started
      ? `已启动一轮后台 AI 复核${res.data.retried ? `（已重入队 ${res.data.retried} 条失败样本）` : ''}`
      : '当前已有 AI 复核任务正在运行，请稍后刷新查看结果'
    MessagePlugin.success(msg)
    emit('saved')
  } catch {
    MessagePlugin.error('触发立即复核失败，请核对复核模型配置')
  } finally {
    runningNow.value = false
  }
}

async function save() {
  saving.value = true
  try {
    const perRun = Math.max(1, Math.min(100, Number(form.per_run) || 1))
    const dailyLimit = Math.max(perRun, Math.min(10000, Number(form.daily_limit) || perRun))
    form.per_run = perRun
    form.daily_limit = dailyLimit
    await saveQualitySettings({ ...form, model_id: form.model_id || '' })
    MessagePlugin.success('Octo 复核设置已保存')
    emit('saved')
    emit('update:visible', false)
  } catch {
    MessagePlugin.error('保存设置失败，请检查参数范围或权限')
  } finally {
    saving.value = false
  }
}
</script>

<style scoped lang="less">
.settings-form { display: grid; gap: 14px; }
.status-card {
  display: grid;
  gap: 10px;
  padding: 12px;
  border-radius: var(--app-radius-md);
  border: 1px solid var(--td-component-border);
  background: var(--td-bg-color-secondarycontainer);
}
.stat-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
.stat-box {
  padding: 8px 10px;
  border-radius: var(--app-radius-sm);
  background: var(--td-bg-color-container);
  border: 1px solid var(--td-component-border);
}
.stat-box small { display: block; font-size: var(--app-text-xs); color: var(--td-text-color-placeholder); }
.stat-box b { display: block; margin-top: 2px; font-size: var(--app-text-base); }
.err-txt { color: var(--td-error-color); }
.run-bar { display: flex; justify-content: space-between; align-items: center; gap: 8px; flex-wrap: wrap; padding-top: 4px; border-top: 1px dashed var(--td-component-border); }
.row-between { display: flex; justify-content: space-between; align-items: center; font-size: var(--app-text-base); }
.two-col { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
.fld { display: grid; gap: 5px; font-size: var(--app-text-md); color: var(--td-text-color-secondary); }
.warn-hint { color: var(--td-warning-color); font-size: var(--app-text-sm); }
</style>
