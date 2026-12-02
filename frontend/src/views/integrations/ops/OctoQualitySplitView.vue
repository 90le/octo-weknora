<template>
  <div class="q-shell">
    <div class="q-subbar">
      <div class="row-gap">
        <div class="seg">
          <button type="button" :aria-pressed="sub === 'review'" @click="sub = 'review'">
            样本复核流水线 ({{ page?.total ?? 0 }})
          </button>
          <button type="button" :aria-pressed="sub === 'insight'" @click="sub = 'insight'">
            问题组与相似候选 ({{ (page?.stats.groups?.length ?? 0) }})
          </button>
        </div>
        <t-select
          v-if="sub === 'review' && topicOptions.length"
          v-model="qTopic"
          size="small"
          clearable
          filterable
          style="width: 160px"
          placeholder="全部业务主题"
          :options="topicOptions"
          @change="resetAndLoad"
        />
      </div>
      <div class="subbar-r">
        <span v-if="sub === 'review'" class="mini kbd-hint">
          快捷键 <kbd>J</kbd>/<kbd>K</kbd> 切条 · <kbd>1</kbd> 无需处理 · <kbd>2</kbd> 归并问题 · <kbd>3</kbd> 登记新问题
        </span>
        <t-button size="small" variant="outline" :loading="retrying" @click="retryAllFailed">重跑失败复核</t-button>
        <t-button size="small" variant="outline" @click="emit('open-settings')">复核模型与预算</t-button>
      </div>
    </div>

    <t-loading :loading="loading" class="q-main">
      <div v-if="sub === 'review'" class="split-shell">
        <!-- Left Paginated List -->
        <div class="split-list">
          <t-alert v-if="page?.truncated" theme="warning" :close="false" class="trunc-alert">
            当前窗口已触及 12,000 条样本上限，建议缩短时间范围核对完整记录。
          </t-alert>
          <t-alert v-if="batchNotice" theme="info" close @close="batchNotice = ''">
            {{ batchNotice }}
          </t-alert>
          <div class="list-hd">
            <div class="pills">
              <button
                v-for="f in filterTabs"
                :key="f.v"
                type="button"
                class="pill-btn"
                :aria-pressed="qFilter === f.v"
                @click="pickFilter(f.v)"
              >
                {{ f.label }}
              </button>
            </div>
            <div class="list-meta">
              <t-checkbox :checked="allChecked" @change="toggleAll">全选本页</t-checkbox>
              <span class="mini">共 {{ page?.total ?? 0 }} 条 · 第 {{ pageNum }}/{{ totalPages }} 页</span>
            </div>
          </div>

          <div class="list-body">
            <div
              v-for="row in rows"
              :key="row.id"
              class="q-card"
              :class="{ active: active?.id === row.id, done: isRowHandled(row) }"
              @click="selectRow(row)"
            >
              <t-checkbox :checked="checkedIds.has(row.id)" @click.stop @change="(v: boolean) => toggleOne(row.id, v)" />
              <div class="min0">
                <div class="q-card-top">
                  <span class="q-card-title">{{ row.question }}</span>
                  <t-tag size="small" variant="light" :theme="rowTone(row)">{{ rowBadge(row) }}</t-tag>
                </div>
                <div class="q-card-ans">{{ row.answer || '（未送达完整答复 / 对话中断）' }}</div>
                <div class="q-card-meta">
                  <t-tag size="small" variant="outline">{{ sourceLabel(row.source_type) }}</t-tag>
                  <span>{{ row.scope_name || '已核验区域' }}</span>
                  <span v-if="row.unanswered_repeats > 1" class="warn-txt">· 反复未答 {{ row.unanswered_repeats }} 次</span>
                  <t-tag v-if="row.unavailable_sources > 0" size="small" theme="danger" variant="light">资料不可读</t-tag>
                  <t-tag v-if="row.review?.disposition" size="small" variant="light">
                    人工：{{ dispositionLabels[row.review.disposition] || row.review.disposition }}
                  </t-tag>
                  <t-tag v-if="row.review?.issue_id" size="small" theme="primary" variant="light">已关联工单</t-tag>
                </div>
              </div>
            </div>
            <t-empty v-if="!rows.length && !loading" description="当前筛选条件下没有问答样本" style="padding: 40px 0" />
          </div>

          <div v-if="(page?.total ?? 0) > pageSize" class="list-pager">
            <t-pagination
              v-model="pageNum"
              :total="page?.total ?? 0"
              :page-size="pageSize"
              :show-page-size="false"
              size="small"
              theme="simple"
              @current-change="load"
            />
          </div>
        </div>

        <!-- Right Sticky Review Panel (collapses cleanly on narrow viewports) -->
        <div class="split-detail" :class="{ 'mobile-open': mobileDetailOpen }">
          <template v-if="active">
            <div class="sd-hd">
              <div class="min0">
                <div class="sd-title-row">
                  <h3>{{ active.question }}</h3>
                  <t-tag size="small" variant="light">{{ sourceLabel(active.source_type) }}</t-tag>
                  <t-tag v-if="active.review?.topic" size="small" theme="primary" variant="outline">{{ active.review.topic }}</t-tag>
                </div>
                <div class="mini">
                  {{ active.asker_name || '成员' }} · {{ formatTime(active.created_at) }} · {{ active.scope_name }} ·
                  <span class="msg-ref" :title="active.id" @click="copyMsgId(active.id)">{{ shortMsgId(active.id) }}</span>
                </div>
              </div>
              <div class="sd-nav">
                <span class="mini">{{ activeIndex + 1 }} / {{ rows.length }}</span>
                <t-button size="small" variant="outline" :disabled="activeIndex <= 0" @click="step(-1)">↑ K</t-button>
                <t-button size="small" variant="outline" :disabled="activeIndex >= rows.length - 1" @click="step(1)">↓ J</t-button>
                <t-button size="small" variant="text" class="only-narrow" @click="mobileDetailOpen = false">关闭</t-button>
              </div>
            </div>

            <div class="sd-body">
              <!-- 3-Column Independent Judgment Chain -->
              <section class="chain-grid" aria-label="独立判断链">
                <div class="chain-box">
                  <small>1. AI 复核建议（仅作草稿）</small>
                  <div class="chain-val">
                    <t-tag size="small" variant="light" :theme="aiTagTheme(active)">{{ aiStatusLabel(active) }}</t-tag>
                  </div>
                  <div class="mini">{{ active.review?.reason ? active.review.reason.slice(0, 44) : '可按需触发深度原文取证' }}</div>
                </div>
                <div class="chain-box">
                  <small>2. 人工处置（互不覆盖）</small>
                  <div class="chain-val">
                    <t-tag v-if="active.review?.disposition" size="small" theme="primary" variant="light">
                      {{ dispositionLabels[active.review.disposition] || active.review.disposition }}
                    </t-tag>
                    <t-tag v-else-if="active.review?.issue_id" size="small" theme="success" variant="light">已确认关联/建单</t-tag>
                    <t-tag v-else size="small" theme="warning" variant="light">待人工处置</t-tag>
                  </div>
                  <div class="mini">重跑 AI 复核不会覆盖已有人工决定</div>
                </div>
                <div class="chain-box">
                  <small>3. 关联问题工单</small>
                  <div class="chain-val">
                    <t-button
                      v-if="active.review?.issue_id"
                      size="small"
                      variant="text"
                      theme="primary"
                      style="padding: 0; height: auto"
                      @click="router.push({ name: 'knowledgeIssueDetail', params: { issueId: active.review.issue_id } })"
                    >
                      打开工单 #{{ active.review.issue_id.slice(0, 8) }} →
                    </t-button>
                    <t-tag v-else size="small" variant="outline">未关联工单</t-tag>
                  </div>
                  <div class="mini">支持下方一键登记或归并至已有问题</div>
                </div>
              </section>

              <t-alert v-if="active.source_type === 'dm'" theme="info" :close="false">
                <strong>私聊样本隔离边界（dm: 独立分组）</strong>：仅工作区管理员可见，不与群聊跨范围混并；已支持直接标记人工处置或登记工单，回告仅发回原私聊会话。
              </t-alert>

              <t-alert v-if="isTechnicalOrParseIssue(active)" theme="warning" :close="false">
                <strong>故障与缺口边界提示（R06）</strong>：该轮问答存在对话中断、检索警告或不可读取资料，不能直接按已证实知识缺口登记；已默认类型设为「Bug / 故障排查」。
              </t-alert>

              <div class="bubble user">
                <div class="bubble-hd"><b>{{ active.asker_name || '用户' }}（原始提问）</b><span>{{ active.scope_name }}</span></div>
                <OctoMarkdown :text="active.question" />
              </div>

              <div class="bubble">
                <div class="bubble-hd">
                  <b>{{ active.bot_name || 'Octo Bot' }}（当时答复）</b>
                  <t-tag size="small" :theme="active.interrupted ? 'danger' : 'success'" variant="light">
                    {{ active.interrupted ? 'is_completed=false 中途中断' : outcomeLabels[active.outcome] || '已完成' }}
                  </t-tag>
                </div>
                <OctoMarkdown :text="active.answer" empty="（未生成完整答复）" />
                <details v-if="active.agent_trace?.length" class="trace-det">
                  <summary>查看 Agent 工具检索轨迹（{{ active.agent_trace.length }} 步）</summary>
                  <div class="src-tags" style="margin-top: 6px">
                    <t-tag v-for="(tr, idx) in active.agent_trace" :key="idx" size="small" variant="outline">
                      {{ idx + 1 }}. {{ tr }}
                    </t-tag>
                  </div>
                </details>
                <div v-if="active.sources?.length" class="src-list">
                  <span class="mini">命中资产线索（{{ active.sources.length }} 条 · 当前不可读 {{ active.unavailable_sources }} 条）：</span>
                  <div class="src-tags">
                    <t-tag v-for="(s, i) in active.sources" :key="i" size="small" variant="outline">
                      {{ s.wiki_slug || s.chunk_id || s.library }}
                    </t-tag>
                  </div>
                </div>
              </div>

              <!-- On-Demand Deep AI Evidence Analysis & Background Review -->
              <div class="ai-card" :class="{ err: active.review?.state === 'failed' }">
                <div class="row-between">
                  <b>AI 深度原文取证与核查摘要</b>
                  <div class="row-gap">
                    <t-select
                      v-model="analyzeKbId"
                      size="small"
                      :options="kbSelectOpts"
                      filterable
                      placeholder="核查知识库"
                      style="width: 165px"
                    />
                    <t-button
                      v-if="active.review?.state === 'failed'"
                      size="small"
                      theme="danger"
                      variant="outline"
                      :loading="retrying"
                      @click="retrySingle(active.id)"
                    >
                      重试后台复核
                    </t-button>
                    <t-button
                      size="small"
                      theme="primary"
                      variant="outline"
                      :loading="analyzing"
                      :disabled="!analyzeKbId"
                      @click="runDeepAnalyze"
                    >
                      AI 深度取证复核
                    </t-button>
                  </div>
                </div>
                <t-alert v-if="analyzeError" theme="warning" :close="false">{{ analyzeError }}</t-alert>
                <template v-if="deepDraft">
                  <div class="row-gap">
                    <t-tag size="small" theme="primary" variant="light">{{ categoryLabels[deepDraft.finding.category] || deepDraft.finding.category }}</t-tag>
                    <b>{{ deepDraft.finding.title }}</b>
                  </div>
                  <p class="ai-reason">{{ deepDraft.finding.reason }}</p>
                  <div v-if="deepDraft.finding.suggestion" class="mini"><b>补充建议：</b>{{ deepDraft.finding.suggestion }}</div>
                  <div v-if="deepDraft.finding.evidence?.length" class="quote-list">
                    <blockquote v-for="(ev, idx) in deepDraft.finding.evidence" :key="idx" class="ev-quote">
                      <small>{{ deepDraft.excerpts.find((e) => e.id === ev.ref)?.label || ev.ref }}</small>
                      <div>{{ ev.quote }}</div>
                    </blockquote>
                  </div>
                  <details v-for="src in deepDraft.excerpts.filter((x) => x.id.startsWith('S'))" :key="src.id" class="trace-det">
                    <summary>{{ src.label }} · {{ src.status === 'current' ? '当前资料可读取' : '当前不可读取' }}</summary>
                    <p v-if="src.text" class="mini" style="margin-top: 6px; white-space: pre-wrap">{{ src.text }}</p>
                  </details>
                </template>
                <p v-else-if="active.review?.reason" class="ai-reason">{{ active.review.reason }}</p>
                <p v-else class="mini">选择目标知识库并点击「AI 深度取证复核」，对照现行文档与 Wiki 生成可核对原文摘录（不改动人工处置）。</p>
              </div>
            </div>

            <!-- Sticky Action Dock: 3 Independent Workflows + Shortcuts 1 / 2 / 3 -->
            <div class="sd-dock">
              <div v-if="dockMode === 'link'" class="dock-panel">
                <div class="row-between">
                  <b>归并至已有问题（累计同根因证据，不重复建单）</b>
                  <t-button size="small" variant="text" @click="dockMode = ''">收起</t-button>
                </div>
                <div class="row-gap">
                  <t-select
                    v-model="linkIssueId"
                    :options="linkIssueOpts"
                    :loading="loadingLinkIssues"
                    filterable
                    placeholder="搜索当前授权范围内的已有工单..."
                    style="flex: 1; min-width: 240px"
                  />
                  <t-button theme="primary" size="small" :loading="submitting" :disabled="!linkIssueId" @click="submitLinkIssue">
                    确认归并
                  </t-button>
                </div>
              </div>

              <div v-else-if="dockMode === 'new'" class="dock-panel">
                <div class="row-between">
                  <b>确认登记新问题（建单后直达工单工作台）</b>
                  <t-button size="small" variant="text" @click="dockMode = ''">收起</t-button>
                </div>
                <div class="form-grid">
                  <t-input v-model="newIssue.title" placeholder="问题标题 *" class="full" :maxlength="120" />
                  <t-select v-model="newIssue.kbId" :options="kbSelectOpts" placeholder="所属产品知识库 *" filterable @change="loadNewIssueContacts" />
                  <t-select v-model="newIssue.kind" :options="kindOpts" />
                  <t-select
                    v-model="newIssue.contactId"
                    :options="newIssueContacts"
                    clearable
                    filterable
                    placeholder="业务联系人（可选，留空不阻断）"
                    class="full"
                  />
                  <t-input v-model="newIssue.note" placeholder="核查结论或需要补充的口径（可选）" class="full" />
                </div>
                <t-alert v-if="isTechnicalOrParseIssue(active) && newIssue.kind === 'missing'" theme="warning" :close="false">
                  R06 提醒：当前样本为对话中断或解析/检索异常，建议改选「Bug 反馈」而非「知识缺口」。
                </t-alert>
                <div class="row-between">
                  <span class="mini">仅记录归属，不会自动修改知识库或发送通知</span>
                  <t-button theme="primary" size="small" :loading="submitting" @click="submitNewIssue">确认登记并进入处理 →</t-button>
                </div>
              </div>

              <div class="dock-actions">
                <div class="dock-l">
                  <t-button size="small" theme="success" variant="outline" :loading="submitting" @click="applyDisposition('dismiss')">
                    ✓ 无需处理 (1)
                  </t-button>
                  <t-button size="small" variant="outline" :loading="submitting" @click="applyDisposition('seen')">已阅</t-button>
                  <t-button size="small" variant="outline" :loading="submitting" @click="applyDisposition('watch')">观察</t-button>
                  <t-button size="small" variant="outline" @click="openLinkDock">归并已有问题 (2)</t-button>
                  <t-button size="small" theme="primary" variant="outline" @click="dockMode = dockMode === 'new' ? '' : 'new'">
                    + 登记新问题 (3)
                  </t-button>
                </div>
                <t-button
                  v-if="active.review?.issue_id"
                  size="small"
                  theme="primary"
                  @click="router.push({ name: 'knowledgeIssueDetail', params: { issueId: active.review.issue_id } })"
                >
                  打开已关联工单 →
                </t-button>
              </div>
            </div>
          </template>
          <t-empty v-else description="请在左侧选择一条问答样本进行复核" style="margin: auto" />
        </div>
      </div>

      <!-- Sub-View 2: Question Groups & Similar Candidate Governance -->
      <div v-else class="insight-wrap">
        <div class="insight-grid">
          <section class="panel-card">
            <div class="panel-hd">
              <div>
                <h3>已汇总问题组（同问法 + 同授权范围）</h3>
                <small>私聊样本与群聊严格隔离，不跨范围自动合并</small>
              </div>
            </div>
            <t-table :data="page?.stats.groups || []" :columns="groupCols" row-key="id" size="small" empty="当前窗口暂无聚合问题组">
              <template #actions="{ row }">
                <div class="row-gap">
                  <t-button size="small" variant="text" theme="primary" @click="drillGroup(row)">查看样本</t-button>
                  <t-button v-if="row.count > 1 && !String(row.id).startsWith('dm:')" size="small" variant="text" @click="splitGroup(row)">
                    拆分示例
                  </t-button>
                </div>
              </template>
            </t-table>
          </section>

          <section class="panel-card">
            <div class="panel-hd">
              <div>
                <h3>语义相似候选</h3>
                <small>条件一致可合并归组，适用条件不同请保留独立</small>
              </div>
            </div>
            <div class="panel-bd grid10">
              <div v-for="(pair, idx) in page?.stats.similar || []" :key="idx" class="sim-card">
                <div class="sim-title">「{{ pair.a.question }}」 ↔ 「{{ pair.b.question }}」</div>
                <div class="mini">
                  组 A：{{ pair.a.count }} 次 / {{ pair.a.users }} 人 ｜ 组 B：{{ pair.b.count }} 次 / {{ pair.b.users }} 人
                </div>
                <div class="row-gap">
                  <t-button size="small" theme="primary" variant="outline" :loading="submitting" @click="mergeSimilarPair(pair)">
                    合并 B 到 A
                  </t-button>
                  <t-button size="small" variant="text" @click="drillGroup(pair.a)">核对样本</t-button>
                </div>
              </div>
              <t-empty v-if="!(page?.stats.similar || []).length" description="当前窗口暂无相似问法合并候选" />
            </div>
          </section>
        </div>
      </div>
    </t-loading>

    <!-- Multi-Scope & Private-DM Safe Floating Batch Bar -->
    <div v-if="checkedIds.size > 0 && sub === 'review'" class="float-bar">
      <b>已选 {{ checkedIds.size }} 条问答</b>
      <t-button size="small" variant="outline" :loading="submitting" @click="bulkAction('disposition', 'dismiss')">无需处理</t-button>
      <t-button size="small" variant="outline" :loading="submitting" @click="bulkAction('disposition', 'seen')">已阅</t-button>
      <t-button size="small" variant="outline" :loading="submitting" @click="bulkAction('disposition', 'watch')">观察</t-button>
      <t-button size="small" variant="outline" :loading="submitting" @click="openTopicDialog">设置主题</t-button>
      <t-button size="small" variant="outline" :loading="submitting" @click="bulkAction('review', '')">加入 AI 复核</t-button>
      <t-button size="small" variant="text" @click="checkedIds.clear()">取消选择</t-button>
    </div>

    <t-dialog v-model:visible="topicDialogOpen" header="批量设置业务主题" width="420px" @confirm="confirmBulkTopic">
      <t-input v-model="bulkTopicInput" placeholder="输入简短业务主题，例如：售后 · 退货" :maxlength="120" />
    </t-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { MessagePlugin } from 'tdesign-vue-next'
import {
  analyzeQuality,
  batchQuality,
  convertQualityToIssue,
  listContacts,
  listIssues,
  listQuality,
  retryFailedQuality,
  type IssueKind,
  type QualityDraft,
  type QualityGroup,
  type QualityPage,
  type QualityRow,
} from '@/api/octo-business'
import OctoMarkdown from '../OctoMarkdown.vue'
import { defaultIssueKindForQA, opsScope, resolveScopeQuery } from './useOctoOpsScope'

const props = defineProps<{ kbs: Array<{ id: string; name: string }> }>()
const emit = defineEmits<{ 'open-settings': []; 'counts-stale': [] }>()
const route = useRoute()
const router = useRouter()

const sub = ref<'review' | 'insight'>(route.query.tab === 'insight' ? 'insight' : 'review')
const qFilter = ref(String(route.query.filter || 'attention'))
const qTopic = ref(String(route.query.topic || ''))
const qGroup = ref(String(route.query.group || ''))
const pageNum = ref(1)
const pageSize = 20
const loading = ref(false)
const retrying = ref(false)
const submitting = ref(false)
const analyzing = ref(false)
const page = ref<QualityPage | null>(null)
const activeId = ref(String(route.query.sample || ''))
const mobileDetailOpen = ref(false)
const checkedIds = reactive(new Set<string>())
const batchNotice = ref('')
const dockMode = ref<'' | 'new' | 'link'>('')

const analyzeKbId = ref('')
const deepDraft = ref<QualityDraft | null>(null)
const analyzeError = ref('')

const linkIssueId = ref('')
const linkIssueOpts = ref<Array<{ label: string; value: string }>>([])
const loadingLinkIssues = ref(false)

const topicDialogOpen = ref(false)
const bulkTopicInput = ref('')

const newIssue = reactive<{ title: string; kbId: string; kind: IssueKind; contactId: string; note: string }>({
  title: '',
  kbId: '',
  kind: 'missing',
  contactId: '',
  note: '',
})
const newIssueContacts = ref<Array<{ label: string; value: string }>>([])

const filterTabs = [
  { v: 'attention', label: '待关注' },
  { v: 'all', label: '全部' },
  { v: 'process', label: 'AI 建议处理' },
  { v: 'repeated', label: '反复未答' },
  { v: 'abnormal', label: '中断/失败' },
  { v: 'unavailable', label: '资料不可读' },
  { v: 'dm', label: '仅私聊' },
  { v: 'watch', label: '建议观察' },
  { v: 'dismiss', label: '建议无需处理' },
  { v: 'linked', label: '已关联问题' },
  { v: 'done', label: '已处理' },
]

const outcomeLabels: Record<string, string> = {
  answered: '有答复',
  suspected_gap: '疑似未答',
  failed: '处理失败',
  retrieval_warning: '检索警告',
}
const dispositionLabels: Record<string, string> = {
  seen: '已阅',
  watch: '观察',
  dismiss: '无需处理',
}
const categoryLabels: Record<string, string> = {
  missing: '疑似资料缺口',
  citation: '疑似引用问题',
  outdated: '资料需核查',
  technical: '技术或检索问题',
  adequate: '现有答复可用',
  uncertain: '证据不足',
}
const kindOpts = [
  { value: 'missing', label: '知识缺口' },
  { value: 'bug', label: 'Bug / 故障反馈' },
  { value: 'suggestion', label: '优化建议' },
]
const groupCols = [
  { colKey: 'question', title: '代表问法' },
  { colKey: 'count', title: '频次', width: 76 },
  { colKey: 'users', title: '人数', width: 76 },
  { colKey: 'gaps', title: '疑似未答', width: 92 },
  { colKey: 'actions', title: '操作', width: 150, align: 'right' as const },
]

const rows = computed(() => page.value?.rows || [])
const totalPages = computed(() => Math.max(1, Math.ceil((page.value?.total ?? 0) / pageSize)))
const active = computed(() => rows.value.find((r) => r.id === activeId.value) || rows.value[0] || null)
const activeIndex = computed(() => (active.value ? rows.value.findIndex((r) => r.id === active.value!.id) : -1))
const allChecked = computed(() => rows.value.length > 0 && rows.value.every((r) => checkedIds.has(r.id)))
const kbSelectOpts = computed(() =>
  props.kbs.filter((k) => !k.name.startsWith('__')).map((k) => ({ label: k.name, value: k.id })),
)
const topicOptions = computed(() => (page.value?.stats.topics || []).map((t) => ({ label: `${t.label} (${t.count})`, value: t.label })))

function sourceLabel(t?: string) {
  if (t === 'dm') return '私聊'
  if (t === 'subarea') return '子区'
  return '主群'
}
function isRowHandled(r: QualityRow) {
  return Boolean(r.review?.disposition || r.review?.issue_id)
}
function isTechnicalOrParseIssue(r: QualityRow) {
  return Boolean(r.interrupted || r.outcome === 'failed' || r.outcome === 'retrieval_warning' || r.unavailable_sources > 0)
}
function aiStatusLabel(r: QualityRow) {
  if (!r.review || !r.review.state) return '未分析'
  if (r.review.state === 'queued') return '排队复核'
  if (r.review.state === 'working') return '分析中'
  if (r.review.state === 'failed') return 'AI 复核失败'
  const map: Record<string, string> = { process: '建议处理', watch: '建议观察', dismiss: '建议无需处理', uncertain: '证据不足' }
  return map[r.review.suggestion] || '已复核'
}
function aiTagTheme(r: QualityRow): 'danger' | 'warning' | 'success' | 'primary' | 'default' {
  if (r.review?.state === 'failed') return 'danger'
  if (r.review?.suggestion === 'process') return 'warning'
  if (r.review?.suggestion === 'dismiss') return 'success'
  if (r.review?.suggestion === 'watch') return 'primary'
  return 'default'
}
function rowBadge(r: QualityRow) {
  if (r.interrupted) return '对话中断'
  if (r.review?.state === 'failed') return 'AI 复核失败'
  if (r.review?.suggestion === 'process') return '建议处理'
  if (r.outcome === 'suspected_gap') return '疑似缺口'
  if (r.outcome === 'retrieval_warning') return '检索异常'
  return outcomeLabels[r.outcome] || '待核查'
}
function rowTone(r: QualityRow): 'danger' | 'warning' | 'success' | 'default' {
  if (r.interrupted || r.outcome === 'failed' || r.review?.state === 'failed') return 'danger'
  if (r.review?.suggestion === 'process' || r.outcome === 'suspected_gap' || r.outcome === 'retrieval_warning') return 'warning'
  if (r.review?.suggestion === 'dismiss') return 'success'
  return 'default'
}
function formatTime(v: string) {
  return v ? new Date(v).toLocaleString('zh-CN', { hour12: false }) : ''
}
function shortMsgId(id: string) {
  if (!id) return ''
  const parts = id.split(':')
  const tail = parts[parts.length - 1] || id
  return `消息 #${tail.length > 10 ? tail.slice(-8) : tail}`
}
function copyMsgId(id: string) {
  if (!id) return
  navigator.clipboard?.writeText(id).then(() => MessagePlugin.success('已复制完整消息编号')).catch(() => {})
}

function selectRow(row: QualityRow) {
  activeId.value = row.id
  mobileDetailOpen.value = true
  dockMode.value = ''
  deepDraft.value = null
  analyzeError.value = ''
  const defaultKb = row.review?.library_id || opsScope.lockedKbId || opsScope.kbId || kbSelectOpts.value[0]?.value || ''
  analyzeKbId.value = defaultKb
  newIssue.title = row.question.slice(0, 80)
  newIssue.kbId = defaultKb
  newIssue.kind = defaultIssueKindForQA(row)
  newIssue.contactId = ''
  newIssue.note = row.review?.reason || ''
  if (defaultKb) void loadNewIssueContacts(defaultKb)
}

function step(delta: number) {
  const next = rows.value[activeIndex.value + delta]
  if (next) selectRow(next)
}
function toggleOne(id: string, checked: boolean) {
  if (checked) checkedIds.add(id)
  else checkedIds.delete(id)
}
function toggleAll(checked: boolean) {
  checkedIds.clear()
  if (checked) rows.value.forEach((r) => checkedIds.add(r.id))
}
function pickFilter(v: string) {
  qFilter.value = v
  qGroup.value = ''
  pageNum.value = 1
  void load()
}
function resetAndLoad() {
  pageNum.value = 1
  void load()
}

async function loadNewIssueContacts(kbId: string) {
  newIssueContacts.value = []
  if (!kbId) return
  try {
    const res = await listContacts(kbId)
    newIssueContacts.value = (res.data || []).map((c) => ({
      value: c.id,
      label: [c.name, c.topic, c.is_default ? '默认' : ''].filter(Boolean).join(' · '),
    }))
  } catch {
    newIssueContacts.value = []
  }
}

async function load() {
  loading.value = true
  try {
    const q = resolveScopeQuery(opsScope)
    const isDmOnly = qFilter.value === 'dm'
    const res = await listQuality(q.scope_id, {
      library_id: q.knowledge_base_id || undefined,
      keyword: q.keyword || undefined,
      filter: isDmOnly ? 'all' : qFilter.value,
      topic: qTopic.value || undefined,
      group: qGroup.value || undefined,
      source_type: isDmOnly ? 'dm' : q.source_type || undefined,
      channel_id: q.channel_id || undefined,
      include_dm: true,
      from: q.from,
      to: q.to,
      page: pageNum.value,
      page_size: pageSize,
    })
    page.value = res.data
    checkedIds.clear()
    if (res.data.rows.length && !res.data.rows.some((r) => r.id === activeId.value)) {
      selectRow(res.data.rows[0]!)
    }
  } catch {
    MessagePlugin.error('加载问答质量样本失败，请检查权限与服务状态')
  } finally {
    loading.value = false
  }
}

async function runDeepAnalyze() {
  if (!active.value || !analyzeKbId.value || analyzing.value) return
  analyzing.value = true
  analyzeError.value = ''
  try {
    const res = await analyzeQuality({
      scope_id: active.value.source_type === 'dm' ? '' : active.value.scope_id || '',
      library_id: analyzeKbId.value,
      message_ids: [active.value.id],
      use_review: false,
    })
    deepDraft.value = res.data
    if (res.data.finding.title) newIssue.title = res.data.finding.title
    if (res.data.finding.reason) newIssue.note = res.data.finding.reason
    MessagePlugin.success('AI 深度取证完成（已保留原人工处置）')
    await load()
  } catch {
    analyzeError.value = '深度取证未能生成可核对证据，请核对目标知识库、复核模型与权限后重试。'
  } finally {
    analyzing.value = false
  }
}

async function retryAllFailed() {
  retrying.value = true
  try {
    const res = await retryFailedQuality({})
    MessagePlugin.success(`已重跑 ${res.data.retried} 条失败的 AI 复核`)
    await load()
  } catch {
    MessagePlugin.error('重跑失败复核出错')
  } finally {
    retrying.value = false
  }
}

async function retrySingle(messageId: string) {
  retrying.value = true
  try {
    await retryFailedQuality({ message_id: messageId })
    MessagePlugin.success('已重新入队 AI 复核')
    await load()
  } finally {
    retrying.value = false
  }
}

async function applyDisposition(value: string) {
  if (!active.value || submitting.value) return
  submitting.value = true
  try {
    // Pass scope_id: '' so backend qualityBatchV3 handles both group/subarea and private DM cleanly!
    const res = await batchQuality({
      scope_id: active.value.source_type === 'dm' ? '' : active.value.scope_id || '',
      message_ids: [active.value.id],
      action: 'disposition',
      value,
    })
    if (res.data.some((x) => x.state === 'updated')) {
      MessagePlugin.success(`已记录人工处置：${dispositionLabels[value] || '未处置'}`)
      emit('counts-stale')
      await load()
    } else {
      MessagePlugin.warning('未能保存处置，请刷新核对记录权限')
    }
  } catch {
    MessagePlugin.error('保存人工处置失败')
  } finally {
    submitting.value = false
  }
}

async function openLinkDock() {
  dockMode.value = dockMode.value === 'link' ? '' : 'link'
  if (dockMode.value !== 'link') return
  loadingLinkIssues.value = true
  try {
    const res = await listIssues({ visibility: 'active', page: 1, page_size: 100 })
    linkIssueOpts.value = (res.data.items || []).map((iss) => ({
      value: iss.id,
      label: `[${iss.status}] ${iss.title}`,
    }))
  } catch {
    linkIssueOpts.value = []
  } finally {
    loadingLinkIssues.value = false
  }
}

async function submitLinkIssue() {
  if (!active.value || !linkIssueId.value || submitting.value) return
  submitting.value = true
  try {
    const res = await batchQuality({
      scope_id: '',
      message_ids: [active.value.id],
      action: 'link',
      value: linkIssueId.value,
    })
    if (res.data.some((x) => x.state === 'updated')) {
      MessagePlugin.success('已归并至所选问题工单')
      dockMode.value = ''
      emit('counts-stale')
      await load()
    } else {
      MessagePlugin.warning('归并失败：请确认问答样本与目标工单所属知识库一致')
    }
  } catch {
    MessagePlugin.error('归并至已有问题失败')
  } finally {
    submitting.value = false
  }
}

async function bulkAction(action: string, value: string) {
  const ids = Array.from(checkedIds)
  if (!ids.length || submitting.value) return
  submitting.value = true
  try {
    const res = await batchQuality({
      scope_id: '',
      library_id: action === 'review' ? opsScope.lockedKbId || opsScope.kbId || undefined : undefined,
      message_ids: ids,
      action,
      value,
    })
    const ok = res.data.filter((x) => x.state === 'updated').length
    const skipped = res.data.length - ok
    batchNotice.value = `批处理逐项结果：成功 ${ok} 条${skipped ? `，另有 ${skipped} 条因权限、知识库或进行中状态跳过` : ''}。`
    checkedIds.clear()
    emit('counts-stale')
    await load()
  } catch {
    MessagePlugin.error('批量处理失败，请检查所选样本权限')
  } finally {
    submitting.value = false
  }
}

function openTopicDialog() {
  bulkTopicInput.value = ''
  topicDialogOpen.value = true
}

async function confirmBulkTopic() {
  if (!bulkTopicInput.value.trim()) {
    MessagePlugin.warning('请填写业务主题名称')
    return
  }
  topicDialogOpen.value = false
  await bulkAction('topic', bulkTopicInput.value.trim())
}

async function submitNewIssue() {
  if (!active.value || !newIssue.title.trim() || !newIssue.kbId) {
    MessagePlugin.warning('请填写问题标题并选择所属产品知识库')
    return
  }
  submitting.value = true
  try {
    const res = await convertQualityToIssue(active.value.id, {
      scope_id: active.value.scope_id,
      channel_id: active.value.channel_id,
      is_direct: active.value.source_type === 'dm',
      title: newIssue.title.trim(),
      knowledge_base_id: newIssue.kbId,
      kind: newIssue.kind,
      note: newIssue.note.trim(),
      contact_id: newIssue.contactId || undefined,
    })
    MessagePlugin.success('已登记为新问题，正在进入工单工作台')
    emit('counts-stale')
    router.push({ name: 'knowledgeIssueDetail', params: { issueId: res.data.id } })
  } catch {
    MessagePlugin.error('登记问题失败')
  } finally {
    submitting.value = false
  }
}

function drillGroup(g: QualityGroup) {
  sub.value = 'review'
  qFilter.value = 'all'
  qGroup.value = g.id
  pageNum.value = 1
  void load()
}

async function splitGroup(g: QualityGroup) {
  if (!g.example_id || submitting.value) return
  submitting.value = true
  try {
    const res = await batchQuality({ scope_id: '', message_ids: [g.example_id], action: 'split', value: '' })
    if (res.data.some((x) => x.state === 'updated')) {
      MessagePlugin.success('已拆分为独立问题组')
      await load()
    } else {
      MessagePlugin.warning('当前样本不可拆分（私聊样本保持独立分组）')
    }
  } finally {
    submitting.value = false
  }
}

async function mergeSimilarPair(pair: { a: QualityGroup; b: QualityGroup }) {
  if (!pair.a.example_id || !pair.b.example_id || submitting.value) return
  submitting.value = true
  try {
    const res = await batchQuality({
      scope_id: '',
      message_ids: [pair.b.example_id],
      action: 'merge',
      value: pair.a.example_id,
    })
    if (res.data.some((x) => x.state === 'updated')) {
      MessagePlugin.success('已合并至同一问题组')
      await load()
    } else {
      MessagePlugin.warning('未能合并（跨隔离范围或不同知识库组合禁止自动合并）')
    }
  } finally {
    submitting.value = false
  }
}

function onKeydown(e: KeyboardEvent) {
  const tag = (document.activeElement?.tagName || '').toUpperCase()
  if (['INPUT', 'TEXTAREA', 'SELECT'].includes(tag) || sub.value !== 'review') return
  if (e.key === 'j' || e.key === 'J') step(1)
  else if (e.key === 'k' || e.key === 'K') step(-1)
  else if (e.key === '1') void applyDisposition('dismiss')
  else if (e.key === '2') void openLinkDock()
  else if (e.key === '3') dockMode.value = 'new'
  else if (e.key === 'Escape') {
    dockMode.value = ''
    mobileDetailOpen.value = false
  }
}

watch(
  () => route.query,
  (q) => {
    if (typeof q.filter === 'string' && q.filter !== qFilter.value) qFilter.value = q.filter
    if (typeof q.topic === 'string') qTopic.value = q.topic
    if (typeof q.sample === 'string' && q.sample) activeId.value = q.sample
    if (q.tab === 'insight') sub.value = 'insight'
  },
)

defineExpose({ reload: resetAndLoad })
onMounted(() => {
  void load()
  window.addEventListener('keydown', onKeydown)
})
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
</script>

<style scoped lang="less">
.q-shell { display: flex; flex-direction: column; height: 100%; min-height: 0; }
.q-subbar {
  display: flex; align-items: center; justify-content: space-between; gap: 10px; flex-wrap: wrap;
  padding: 7px 20px; background: var(--td-bg-color-secondarycontainer); border-bottom: 1px solid var(--td-component-border);
}
.seg { display: inline-flex; padding: 2px; border-radius: var(--app-radius-sm); background: var(--td-bg-color-container); border: 1px solid var(--td-component-border); }
.seg button { height: 26px; padding: 0 11px; border: 0; border-radius: var(--app-radius-xs); background: transparent; color: var(--td-text-color-secondary); font-size: var(--app-text-md); cursor: pointer; }
.seg button[aria-pressed='true'] { background: var(--td-brand-color-light); color: var(--td-brand-color); font-weight: 600; }
.subbar-r, .row-gap { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.kbd-hint kbd {
  display: inline-block; padding: 0 4px; border: 1px solid var(--td-component-border);
  border-radius: var(--app-radius-xs); background: var(--td-bg-color-container); font-size: var(--app-text-xs);
}
.q-main { flex: 1; min-height: 0; display: flex; flex-direction: column; }
.split-shell { flex: 1; min-height: 540px; display: grid; grid-template-columns: minmax(340px, 40%) minmax(0, 60%); overflow: hidden; }
.split-list { display: flex; flex-direction: column; border-right: 1px solid var(--td-component-border); background: var(--td-bg-color-container); min-height: 0; }
.list-hd { padding: 10px 14px; border-bottom: 1px solid var(--td-component-border); display: grid; gap: 8px; }
.pills { display: flex; gap: 4px; flex-wrap: wrap; }
.pill-btn { height: 25px; padding: 0 9px; border: 1px solid transparent; border-radius: var(--app-radius-pill); background: transparent; font-size: var(--app-text-sm); color: var(--td-text-color-secondary); cursor: pointer; }
.pill-btn[aria-pressed='true'] { background: var(--td-brand-color-light); border-color: var(--td-brand-color-3); color: var(--td-brand-color); font-weight: 600; }
.list-meta { display: flex; justify-content: space-between; align-items: center; }
.list-body { flex: 1; overflow-y: auto; }
.list-pager { padding: 8px 14px; border-top: 1px solid var(--td-component-border); display: flex; justify-content: flex-end; }
.q-card { display: grid; grid-template-columns: 20px minmax(0, 1fr); gap: 8px; padding: 11px 14px; border-bottom: 1px solid var(--td-component-border); cursor: pointer; }
.q-card:hover { background: var(--td-bg-color-container-hover); }
.q-card.active { background: var(--td-brand-color-light); box-shadow: inset 3px 0 0 var(--td-brand-color); }
.q-card.done .q-card-title { color: var(--td-text-color-secondary); font-weight: 500; }
.q-card-top { display: flex; justify-content: space-between; align-items: center; gap: 6px; }
.q-card-title { font-size: var(--app-text-md); font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.q-card-ans { font-size: var(--app-text-sm); color: var(--td-text-color-secondary); margin-top: 3px; display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
.q-card-meta { margin-top: 6px; display: flex; align-items: center; gap: 6px; flex-wrap: wrap; font-size: var(--app-text-sm); color: var(--td-text-color-placeholder); }
.warn-txt { color: var(--td-warning-color); font-weight: 600; }
.split-detail { display: flex; flex-direction: column; min-height: 0; background: var(--td-bg-color-page); }
.sd-hd { display: flex; justify-content: space-between; align-items: center; gap: 12px; padding: 12px 20px; background: var(--td-bg-color-container); border-bottom: 1px solid var(--td-component-border); }
.sd-title-row { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.sd-title-row h3 { margin: 0; font-size: var(--app-text-lg); }
.sd-nav { display: flex; align-items: center; gap: 6px; flex: 0 0 auto; }
.sd-body { flex: 1; overflow-y: auto; padding: 14px 20px; display: grid; gap: 12px; align-content: start; }
.chain-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; }
.chain-box { padding: 9px 11px; border-radius: var(--app-radius-md); border: 1px solid var(--td-component-border); background: var(--td-bg-color-container); display: grid; gap: 4px; min-width: 0; }
.chain-box small { font-size: var(--app-text-sm); color: var(--td-text-color-placeholder); }
.bubble { padding: 12px 14px; border-radius: var(--app-radius-lg); background: var(--td-bg-color-container); border: 1px solid var(--td-component-border); }
.bubble.user { background: var(--td-brand-color-light); border-color: var(--td-brand-color-3); }
.bubble-hd { display: flex; justify-content: space-between; font-size: var(--app-text-sm); color: var(--td-text-color-placeholder); margin-bottom: 6px; }
.trace-det { margin-top: 8px; padding-top: 8px; border-top: 1px dashed var(--td-component-border); font-size: var(--app-text-sm); }
.trace-det summary { cursor: pointer; font-weight: 500; }
.src-list { margin-top: 8px; padding-top: 8px; border-top: 1px dashed var(--td-component-border); display: grid; gap: 6px; }
.src-tags { display: flex; flex-wrap: wrap; gap: 6px; }
.ai-card { padding: 12px 14px; border-radius: var(--app-radius-lg); background: var(--td-bg-color-container); border: 1px solid var(--td-brand-color-3); border-left: 3px solid var(--td-brand-color); display: grid; gap: 8px; }
.ai-card.err { border-left-color: var(--td-error-color); border-color: var(--td-error-color-3); }
.ai-reason { margin: 0; font-size: var(--app-text-md); line-height: 1.6; }
.quote-list { display: grid; gap: 6px; }
.ev-quote { margin: 0; padding: 8px 10px; border-left: 3px solid var(--td-brand-color); border-radius: 0 var(--app-radius-sm) var(--app-radius-sm) 0; background: var(--td-bg-color-secondarycontainer); font-size: var(--app-text-md); }
.ev-quote small { display: block; color: var(--td-text-color-placeholder); margin-bottom: 2px; }
.sd-dock { padding: 11px 20px; background: var(--td-bg-color-container); border-top: 1px solid var(--td-component-border); display: grid; gap: 10px; }
.dock-panel { padding: 12px; border-radius: var(--app-radius-md); border: 1px solid var(--td-brand-color-3); background: var(--td-bg-color-secondarycontainer); display: grid; gap: 10px; }
.form-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
.form-grid .full { grid-column: 1 / -1; }
.dock-actions, .dock-l, .row-between { display: flex; justify-content: space-between; align-items: center; gap: 8px; flex-wrap: wrap; }
.float-bar { position: fixed; bottom: 20px; left: 50%; transform: translateX(-50%); display: flex; align-items: center; gap: 8px; flex-wrap: wrap; padding: 9px 16px; border-radius: var(--app-radius-lg); background: var(--td-text-color-primary); color: var(--td-bg-color-container); z-index: 40; box-shadow: 0 12px 32px rgba(0,0,0,0.22); }
.insight-wrap { padding: 18px 22px; max-width: 1440px; margin: 0 auto; width: 100%; overflow-y: auto; }
.insight-grid { display: grid; grid-template-columns: minmax(0, 1.45fr) minmax(0, 1fr); gap: 14px; align-items: start; }
.panel-card { background: var(--td-bg-color-container); border: 1px solid var(--td-component-border); border-radius: var(--app-radius-lg); overflow: hidden; }
.panel-hd { display: flex; justify-content: space-between; align-items: center; padding: 12px 16px; border-bottom: 1px solid var(--td-component-border); }
.panel-hd h3 { margin: 0; font-size: var(--app-text-base); }
.panel-hd small { font-size: var(--app-text-sm); color: var(--td-text-color-placeholder); }
.panel-bd { padding: 12px 16px; }
.grid10 { display: grid; gap: 10px; }
.sim-card { padding: 11px 12px; border: 1px solid var(--td-component-border); border-radius: var(--app-radius-md); display: grid; gap: 6px; }
.sim-title { font-size: var(--app-text-md); font-weight: 600; }
.min0 { min-width: 0; }
.mini { font-size: var(--app-text-sm); color: var(--td-text-color-placeholder); }
.msg-ref { cursor: pointer; text-decoration: underline dotted; }
.msg-ref:hover { color: var(--td-brand-color); }
.only-narrow { display: none; }
@media (max-width: 1280px) {
  .split-shell { grid-template-columns: minmax(0, 1fr); }
  .split-detail { display: none; position: fixed; inset: 54px 0 0 auto; width: min(680px, 100vw); z-index: 50; box-shadow: -8px 0 28px rgba(0, 0, 0, 0.2); border-left: 1px solid var(--td-component-border); }
  .split-detail.mobile-open { display: flex; }
  .only-narrow { display: inline-flex; }
  .insight-grid, .chain-grid { grid-template-columns: minmax(0, 1fr); }
}
</style>
