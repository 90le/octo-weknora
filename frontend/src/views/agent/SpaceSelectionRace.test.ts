import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'
import * as vue from 'vue'
import { fixture, flush } from '../../test-utils/vueFixture'

const plain = <T>(value: T): T => JSON.parse(JSON.stringify(value))

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: Error) => void
  const promise = new Promise<T>((accept, fail) => { resolve = accept; reject = fail })
  return { promise, resolve, reject }
}

function commonDeps(scopeRef: vue.Ref<string>) {
  return {
    'vue-router': {
      useRoute: () => vue.reactive({ query: {} }),
      useRouter: () => ({ push() {}, replace() {} }),
    },
    'vue-i18n': { useI18n: () => ({ t: (key: string) => key }) },
    'tdesign-vue-next': {
      MessagePlugin: { success() {}, error() {}, warning() {}, info() {} },
      Icon: {},
    },
    '@/composables/useAssistantPageContext': { useAssistantPageContext() {} },
    '@/stores/auth': {
      useAuthStore: () => ({ hasRole: () => true, user: { id: 'u-1' }, isLiteMode: false }),
    },
    '@/stores/ui': { useUIStore: () => ({ showKBEditorModal: false }) },
    '@/stores/settings': { useSettingsStore: () => ({}) },
    '@/stores/menu': { useMenuStore: () => ({}) },
    '@/stores/organization': {
      useOrganizationStore: () => ({
        sharedAgents: [],
        organizations: [],
        resourceCounts: null,
        fetchOrganizations: async () => {},
        fetchSharedAgents: async () => {},
      }),
    },
    '@/stores/chatResources': {
      useChatResourcesStore: () => ({
        fetchAgentsForList: async () => ({ success: true, data: [] }),
      }),
    },
    '@/api/agent': { deleteAgent: async () => {}, copyAgent: async () => {} },
    '@/api/chat/index': { createSessions: async () => {} },
    '@/composables/useTenantModelReadiness': {
      useTenantModelReadiness: () => ({
        loaded: vue.ref(true),
        isReadyForAgent: vue.ref(true),
        isReadyForDocumentKb: vue.ref(true),
      }),
    },
    '@/composables/useListUrlState': {
      useListUrlState: () => ({ scope: scopeRef, creator: vue.ref('all'), query: vue.ref('') }),
    },
    '@/composables/useResourcePins': {
      useResourcePins: () => ({
        favorites: vue.ref([]),
        recents: vue.ref([]),
        isFavorite: () => false,
        toggleFavorite() {},
        touchRecent() {},
      }),
    },
    '@/components/settings/useConfirmDelete': {
      useConfirmDelete: () => ({ confirmDelete: async () => false }),
    },
    '@/config/contextualGuides': {
      focusAgentEditorSection() {},
      markContextualGuideDone() {},
    },
    '@/config/settingsRoute': { integrationSectionKey: 'integration' },
    '@/utils/resourceListSearch': { matchesResourceQuery: () => true },
    '@/utils/card-list-badge': { shouldShowResourceOriginBadge: () => false },
    '@/utils/resourceSorting': {
      DEFAULT_RESOURCE_SORT: 'updated_desc',
      sortResourcesWithinGroups: (items: any[]) => items,
    },
    '@/utils/index': { formatStringDate: (d: Date) => d.toISOString() },
  }
}

function agentSetup(t: TestContext, initialScope = 'mine') {
  const scope = vue.ref(initialScope)
  let handler: (orgId: string) => Promise<unknown> = async () => ({ success: true, data: [] })
  const api = {
    listOrganizationSharedAgents: t.mock.fn((orgId: string) => handler(orgId)),
  }
  const { vm } = fixture(t).component(
    new URL('./AgentList.vue', import.meta.url),
    { ...commonDeps(scope), '@/api/organization': api },
  )
  return {
    vm,
    scope,
    api,
    setHandler: (fn: (orgId: string) => Promise<unknown>) => { handler = fn },
  }
}

test('a stale space agent response does not overwrite the newly selected space', async (t) => {
  const { vm, scope, api, setHandler } = agentSetup(t)

  // 切到 org-a，请求挂起
  const first = deferred<unknown>()
  setHandler((orgId) => (orgId === 'org-a' ? first.promise : Promise.resolve({
    success: true, data: [{ id: 'agent-b', name: 'B' }],
  })))
  scope.value = 'org-a'
  await flush()
  assert.equal(vm.spaceAgentsLoading, true)

  // 还没返回就切到 org-b
  scope.value = 'org-b'
  await flush()
  await flush()
  assert.deepEqual(plain(vm.spaceAgentsList.map((a: any) => a.id)), ['agent-b'])
  assert.equal(vm.spaceAgentsLoading, false)

  // 旧请求现在才落地：不得覆盖 org-b 的列表，也不得把 loading 打开
  first.resolve({ success: true, data: [{ id: 'agent-a', name: 'A' }] })
  await flush()
  await flush()
  assert.deepEqual(
    plain(vm.spaceAgentsList.map((a: any) => a.id)),
    ['agent-b'],
    'org-a 的迟到响应覆盖了 org-b 的列表',
  )
  assert.equal(vm.spaceAgentsLoading, false)
  assert.equal(api.listOrganizationSharedAgents.mock.callCount(), 2)
})

test('a stale space agent failure does not clear the newly selected space', async (t) => {
  const { vm, scope, setHandler } = agentSetup(t)

  const first = deferred<unknown>()
  setHandler((orgId) => (orgId === 'org-a' ? first.promise : Promise.resolve({
    success: true, data: [{ id: 'agent-b' }],
  })))
  scope.value = 'org-a'
  await flush()

  scope.value = 'org-b'
  await flush()
  await flush()
  assert.deepEqual(plain(vm.spaceAgentsList.map((a: any) => a.id)), ['agent-b'])

  // 旧请求失败：不得清空新列表
  first.reject(new Error('org-a request failed'))
  await flush()
  await flush()
  assert.deepEqual(
    plain(vm.spaceAgentsList.map((a: any) => a.id)),
    ['agent-b'],
    'org-a 的迟到失败清空了 org-b 的列表',
  )
})

test('leaving every space clears the list and the loading flag', async (t) => {
  const { vm, scope, setHandler } = agentSetup(t)

  const pending = deferred<unknown>()
  setHandler(() => pending.promise)
  scope.value = 'recents'
  await flush()
  assert.equal(vm.spaceAgentsList.length, 0)
  assert.equal(vm.spaceAgentsLoading, false)
})
