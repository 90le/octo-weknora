import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'
import * as vue from 'vue'
import { fixture, flush } from '../../test-utils/vueFixture'

interface Row {
  id: string
  username: string
  email: string
  is_active: boolean
  is_system_admin: boolean
  created_at: string
}

function row(id: string, username: string): Row {
  return {
    id,
    username,
    email: `${username}@example.com`,
    is_active: true,
    is_system_admin: false,
    created_at: '2026-12-01T00:00:00Z',
  }
}

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: Error) => void
  const promise = new Promise<T>((accept, fail) => { resolve = accept; reject = fail })
  return { promise, resolve, reject }
}

function response(users: Row[], offset = 0, hasMore = false) {
  return { users, offset, limit: 20, has_more: hasMore }
}

// fetchPage 内部有 await，一次 flush 只推进一轮微任务。
async function settle() {
  for (let i = 0; i < 6; i += 1) await flush()
}

function setup(t: TestContext) {
  const f = fixture(t)
  let handler: (params: any) => Promise<unknown> = async () => response([])
  const api = {
    listAllUsers: t.mock.fn((params: any) => handler(params)),
    setUserStatus: t.mock.fn(async () => ({ is_active: true })),
    promoteUserToSystemAdmin: t.mock.fn(async () => ({ is_system_admin: true })),
    revokeSystemAdmin: t.mock.fn(async () => ({ is_system_admin: false })),
  }
  const { vm } = f.component(
    new URL('./UserManagement.vue', import.meta.url),
    {
      'vue-i18n': { useI18n: () => ({ t: (key: string) => key, locale: vue.ref('zh-CN') }) },
      'tdesign-vue-next': {
        MessagePlugin: { success() {}, error() {}, warning() {}, info() {} },
      },
      '@/stores/auth': { useAuthStore: () => ({ currentUserId: 'me' }) },
      '@/api/system': api,
    },
    { active: true },
  )
  return {
    vm,
    api,
    setHandler: (fn: (params: any) => Promise<unknown>) => { handler = fn },
  }
}

test('the first page is requested without a query parameter', async (t) => {
  const { vm, api } = setup(t)
  await flush()
  assert.equal(api.listAllUsers.mock.callCount(), 1)
  const params = api.listAllUsers.mock.calls[0].arguments[0]
  assert.equal(params.offset, 0)
  assert.equal(params.limit, 20)
  assert.equal(params.q, undefined, '空搜索词不应带上 q 参数')
  assert.equal(vm.users.length, 0)
})

test('typing searches the server instead of filtering the loaded page', async (t) => {
  const { vm, api, setHandler } = setup(t)
  setHandler(async (params) => {
    if (!params.q) return response([row('u1', 'alice'), row('u2', 'bob')], 0, true)
    return response([row('u9', 'alice-from-page-7')], 0, false)
  })
  // 挂载时 immediate watcher 已用默认空实现跑过一轮，这里用真实数据重载一次
  vm.refreshUsers()
  await settle()
  assert.deepEqual(vm.users.map((u: Row) => u.id), ['u1', 'u2'])

  vm.search = 'alice'
  await flush()          // 让 watch 回调先跑，注册防抖定时器
  t.mock.timers.tick(250)
  await settle()

  const last = api.listAllUsers.mock.calls.at(-1)!.arguments[0]
  assert.equal(last.q, 'alice', '搜索词必须发给服务端')
  assert.equal(last.offset, 0, '换搜索词要回到第一页')
  // 关键断言：第 2 页之后的账号也能被搜到
  assert.deepEqual(vm.users.map((u: Row) => u.id), ['u9'])
})

test('clearing the search reloads immediately without waiting for the debounce', async (t) => {
  const { vm, api, setHandler } = setup(t)
  setHandler(async (params) => (params.q ? response([row('u9', 'x')]) : response([row('u1', 'alice')])))
  vm.refreshUsers()
  await settle()

  vm.search = 'x'
  await flush()
  t.mock.timers.tick(250)
  await settle()
  assert.equal(api.listAllUsers.mock.calls.at(-1)!.arguments[0].q, 'x')

  const before = api.listAllUsers.mock.callCount()
  vm.search = ''
  await settle()
  assert.equal(api.listAllUsers.mock.callCount(), before + 1, '清空应立刻重新请求')
  assert.equal(api.listAllUsers.mock.calls.at(-1)!.arguments[0].q, undefined)
})

test('an out-of-order search response does not overwrite the newer one', async (t) => {
  const { vm, api, setHandler } = setup(t)
  const slow = deferred<unknown>()
  setHandler(async (params) => {
    if (params.q === 'slow') return slow.promise
    if (params.q === 'fast') return response([row('u-fast', 'fast')])
    return response([])
  })
  vm.refreshUsers()
  await settle()

  vm.search = 'slow'
  await flush()
  t.mock.timers.tick(250)
  await flush()

  vm.search = 'fast'
  await flush()
  t.mock.timers.tick(250)
  await settle()
  assert.deepEqual(vm.users.map((u: Row) => u.id), ['u-fast'])

  // 先发出的慢请求现在才回来：不得覆盖
  slow.resolve(response([row('u-slow', 'slow')]))
  await settle()
  assert.deepEqual(
    vm.users.map((u: Row) => u.id),
    ['u-fast'],
    '旧的搜索响应覆盖了新的搜索结果',
  )
  assert.equal(api.listAllUsers.mock.calls.at(-1)!.arguments[0].q, 'fast')
})

test('paging keeps the applied query', async (t) => {
  const { vm, api, setHandler } = setup(t)
  setHandler(async (params) => (params.offset === 0
    ? response([row('u1', 'alice')], 0, true)
    : response([row('u21', 'alice2')], 20, false)))
  vm.refreshUsers()
  await settle()

  vm.search = 'alice'
  t.mock.timers.tick(250)
  await flush()
  await flush()

  await vm.fetchPage(20, 'alice')
  await settle()
  const last = api.listAllUsers.mock.calls.at(-1)!.arguments[0]
  assert.equal(last.offset, 20)
  assert.equal(last.q, 'alice', '翻页时要带上当前生效的搜索词')
})
