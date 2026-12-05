<template>
  <section class="reply-box">
    <div class="reply-hd">
      <div>
        <h4>原渠道人工回复</h4>
        <small class="mini">
          {{ issue.is_direct ? '原渠道为 Octo 私聊 · 将由原 Bot 发回原私聊会话' : '通过原 Bot 引用原消息回复，发送前必须二次预览确认' }}
        </small>
      </div>
      <t-tag v-if="hasUncertain" theme="danger" size="small" variant="dark">送达待核对 · 已锁定</t-tag>
      <t-tag v-else-if="sentCount > 0" theme="success" size="small" variant="light">已回告 {{ sentCount }} 次</t-tag>
    </div>

    <t-alert v-if="hasUncertain" theme="error" :close="false">
      存在「送达未确认」的发送记录。为防止向客户/群重复发送，已暂时锁定新发送；请先核对 Octo 原会话并在下方发送记录中确认真实结果。
    </t-alert>

    <template v-if="!issue.archive_state">
      <div class="composer-top">
        <t-select
          v-model="target"
          :options="targets"
          :disabled="busy || hasUncertain"
          size="small"
          style="width: 190px"
          aria-label="回复对象"
        />
        <t-button
          size="small"
          variant="text"
          theme="primary"
          :disabled="busy || hasUncertain"
          @click="prefillDraft"
        >
          填入建议回告草稿
        </t-button>
      </div>
      <t-textarea
        v-model="body"
        :maxlength="750"
        :autosize="{ minRows: 3, maxRows: 7 }"
        :disabled="busy || hasUncertain"
        placeholder="输入要通过原 Bot 发到原会话的回复（建议简明说明最新正确口径或补充材料位置）"
      />
      <div class="composer-ft">
        <span class="mini">{{ body.length }} / 750 字</span>
        <t-button
          variant="outline"
          theme="primary"
          size="small"
          :disabled="!body.trim() || hasUncertain"
          :loading="busy"
          @click="prepare"
        >
          预览并确认回复
        </t-button>
      </div>
    </template>
    <t-alert v-else theme="info" :close="false">归档或回收站中的工单不支持发起原渠道回复，如需回告请先恢复工单。</t-alert>

    <t-alert v-if="error" theme="warning" :close="false">{{ error }}</t-alert>

    <div v-if="history.length" class="hist-wrap">
      <div class="hist-hd">
        <b>发送记录（{{ history.length }}）</b>
        <t-button size="small" variant="text" :loading="loadingHistory" @click="load">刷新</t-button>
      </div>
      <ul class="hist-list">
        <li v-for="row in history" :key="row.id" class="hist-item" :class="row.status">
          <div class="hist-meta">
            <t-tag size="small" variant="light" :theme="phaseTheme(row.status)">
              {{ phases[row.status] || row.status }}
            </t-tag>
            <span>{{ formatTime(row.created_at) }}</span>
            <span>· {{ row.user_name || row.user_uid || '原提问人' }}</span>
            <span v-if="row.receipt" class="mini">· 回执 {{ row.receipt }}</span>
          </div>
          <OctoMarkdown :text="row.body" compact />
          <div v-if="row.status === 'uncertain' || row.status === 'sending'" class="uncertain-ops">
            <span class="mini">请先在 Octo 原会话核对是否已收到此条回复：</span>
            <div class="row-gap">
              <t-button
                size="small"
                theme="success"
                variant="outline"
                :loading="resolvingId === row.id"
                @click="resolveRow(row, 'sent')"
              >
                原会话已收到（标已送达）
              </t-button>
              <t-button
                size="small"
                theme="danger"
                variant="outline"
                :loading="resolvingId === row.id"
                @click="resolveRow(row, 'failed')"
              >
                原会话未收到（解锁重发）
              </t-button>
            </div>
          </div>
        </li>
      </ul>
    </div>

    <t-dialog
      v-model:visible="visible"
      attach="body"
      header="二次确认：发送原渠道人工回复"
      width="560px"
      :confirm-btn="{ content: '确认立即发送', loading: busy, theme: 'primary' }"
      @confirm="send"
    >
      <template v-if="preview">
        <t-alert theme="info" :close="false" class="mb10">
          确认后将由对应 Octo Bot 向原会话发送此回复，请核对目标与内容无误。
        </t-alert>
        <dl class="confirm-dl">
          <dt>发送 Bot</dt>
          <dd>{{ botName || preview.channel_id }}</dd>
          <dt>目标会话</dt>
          <dd>{{ preview.scope_name || (issue.is_direct ? 'Octo 私聊' : issue.scope_name || issue.group_id) }}</dd>
          <dt>引用消息</dt>
          <dd>{{ preview.message_id }}</dd>
          <dt>接收人</dt>
          <dd>{{ preview.user_name || preview.user_uid }}</dd>
        </dl>
        <div class="preview-body">
          <OctoMarkdown :text="preview.body" />
        </div>
      </template>
    </t-dialog>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { MessagePlugin } from 'tdesign-vue-next'
import { listAllIMChannels } from '@/api/agent'
import {
  issueReplies,
  previewIssueReply,
  resolveUncertainReply,
  sendIssueReply,
  type IssueReply,
  type OctoIssue,
} from '@/api/octo-business'
import OctoMarkdown from './OctoMarkdown.vue'

const props = defineProps<{ issue: OctoIssue; latestAnswer?: string }>()
const emit = defineEmits<{ sent: [IssueReply]; resolved: [IssueReply] }>()

const targets = [
  { value: 'question', label: '回复原始提问者' },
  { value: 'feedback', label: '回复反馈提交者' },
]
const phases: Record<string, string> = {
  preview: '预览草稿',
  sent: '已送达',
  sending: '发送中/待核对',
  failed: '已确认未送达',
  blocked: '当前权限已变更',
  uncertain: '送达未确认',
}

const target = ref('question')
const body = ref('')
const busy = ref(false)
const loadingHistory = ref(false)
const resolvingId = ref('')
const error = ref('')
const visible = ref(false)
const preview = ref<IssueReply>()
const history = ref<IssueReply[]>([])
const botName = ref('')

const hasUncertain = computed(() => history.value.some((r) => r.status === 'uncertain' || r.status === 'sending'))
const sentCount = computed(() => history.value.filter((r) => r.status === 'sent').length)

function phaseTheme(status: string): 'success' | 'danger' | 'warning' | 'default' {
  if (status === 'sent') return 'success'
  if (status === 'uncertain' || status === 'sending' || status === 'blocked') return 'danger'
  if (status === 'failed') return 'warning'
  return 'default'
}

function formatTime(v: string) {
  if (!v) return ''
  const d = new Date(v)
  return Number.isNaN(d.getTime())
    ? v
    : d.toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })
}

function prefillDraft() {
  const title = props.issue.title || '您此前咨询的问题'
  const excerpt = (props.latestAnswer || '').trim().slice(0, 320)
  if (props.issue.kind === 'bug') {
    body.value = excerpt
      ? `您好，关于「${title}」此前回答不够准确的问题，我们已核对并更新了知识库口径：\n\n${excerpt}\n\n如仍有疑问欢迎继续 @ 我核对。`
      : `您好，关于「${title}」此前回答不够准确的问题，我们已完成知识库资料核对与修正。目前最新口径已生效，欢迎随时重新提问确认。`
  } else {
    body.value = excerpt
      ? `您好，关于「${title}」的相关资料我们已补充到知识库，最新参考口径如下：\n\n${excerpt}\n\n后续可直接向我咨询最新细节。`
      : `您好，您此前反馈的「${title}」相关文档/口径已补充并同步到知识库，现在可以直接重新提问获取最新答复。`
  }
}

async function load() {
  loadingHistory.value = true
  try {
    const res = await issueReplies(props.issue.id)
    history.value = (res.data || []).filter((r) => r.status !== 'preview')
  } catch {
    error.value ||= '发送记录读取失败。'
  } finally {
    loadingHistory.value = false
  }
}

async function prepare() {
  if (busy.value || hasUncertain.value || !body.value.trim()) return
  busy.value = true
  error.value = ''
  try {
    const response = await previewIssueReply(props.issue.id, target.value, body.value.trim())
    preview.value = response.data
    try {
      const channels = await listAllIMChannels()
      const channel = channels.data.find((item) => item.id === response.data.channel_id)
      botName.value = channel?.name || channel?.bot_identity || ''
    } catch {
      botName.value = ''
    }
    visible.value = true
  } catch {
    error.value = '找不到当前有权限使用的原始消息（如为手工建单或原消息已失联）。可以改选反馈提交者，或直接记录内部处理说明后办结。'
  } finally {
    busy.value = false
  }
}

async function send() {
  if (!preview.value || busy.value) return
  busy.value = true
  try {
    const response = await sendIssueReply(props.issue.id, preview.value.id)
    visible.value = false
    if (response.data.status === 'sent') {
      body.value = ''
      MessagePlugin.success('原渠道回复已送达')
      emit('sent', response.data)
    } else {
      error.value = `${phases[response.data.status] || '发送未完成'}。严禁自动重发，请先核对 Octo 原会话并在下方发送记录中人工确认。`
    }
    await load()
  } catch {
    error.value = '发送结果未确认。请先核对 Octo 原会话并在发送记录中确认结果。'
    visible.value = false
    await load()
  } finally {
    busy.value = false
  }
}

async function resolveRow(row: IssueReply, resolution: 'sent' | 'failed') {
  resolvingId.value = row.id
  error.value = ''
  try {
    const note =
      resolution === 'sent'
        ? '运营已核对 Octo 原会话，确认客户已收到回复'
        : '运营已核对 Octo 原会话，确认未收到，解锁重发'
    const res = await resolveUncertainReply(props.issue.id, row.id, resolution, note)
    MessagePlugin.success(resolution === 'sent' ? '已确认原会话送达' : '已标记为未送达并解锁重发')
    await load()
    emit('resolved', res.data)
    if (resolution === 'sent') emit('sent', res.data)
  } catch {
    MessagePlugin.error('核对结果保存失败，请刷新后重试')
  } finally {
    resolvingId.value = ''
  }
}

watch(
  () => props.issue.id,
  () => {
    body.value = ''
    error.value = ''
    void load()
  },
)
onMounted(load)
</script>

<style scoped lang="less">
.reply-box {
  display: grid;
  gap: 10px;
}
.reply-hd {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 8px;
  flex-wrap: wrap;
}
.reply-hd h4 {
  margin: 0;
  font-size: var(--app-text-base);
}
.composer-top,
.composer-ft,
.hist-hd,
.row-gap {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}
.row-gap {
  justify-content: flex-start;
}
.hist-wrap {
  display: grid;
  gap: 8px;
  padding-top: 8px;
  border-top: 1px dashed var(--td-component-border);
}
.hist-wrap b {
  font-size: var(--app-text-md);
}
.hist-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  gap: 8px;
}
.hist-item {
  display: grid;
  gap: 6px;
  padding: 9px 11px;
  border-radius: var(--app-radius-md);
  border: 1px solid var(--td-component-border);
  background: var(--td-bg-color-secondarycontainer);
  font-size: var(--app-text-md);
}
.hist-item.sent {
  border-color: var(--td-success-color-3);
  background: var(--td-success-color-1);
}
.hist-item.uncertain,
.hist-item.sending {
  border-color: var(--td-error-color-3);
  background: var(--td-error-color-1);
}
.hist-meta {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  font-size: var(--app-text-sm);
  color: var(--td-text-color-secondary);
}
.uncertain-ops {
  display: grid;
  gap: 6px;
  padding-top: 6px;
  border-top: 1px dashed var(--td-error-color-3);
}
.mb10 {
  margin-bottom: 10px;
}
.confirm-dl {
  display: grid;
  grid-template-columns: 76px 1fr;
  gap: 6px 10px;
  margin: 0 0 12px;
  font-size: var(--app-text-md);
}
.confirm-dl dt {
  color: var(--td-text-color-placeholder);
}
.confirm-dl dd {
  margin: 0;
  overflow-wrap: anywhere;
  font-weight: 500;
}
.preview-body {
  padding: 10px 12px;
  border-radius: var(--app-radius-md);
  border: 1px solid var(--td-component-border);
  background: var(--td-bg-color-secondarycontainer);
}
.mini {
  font-size: var(--app-text-sm);
  color: var(--td-text-color-placeholder);
}
</style>
