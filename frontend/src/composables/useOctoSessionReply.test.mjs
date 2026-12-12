import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import vm from 'node:vm'
import ts from 'typescript'
import * as vue from 'vue'

const source = readFileSync(new URL('./useOctoSessionReply.ts', import.meta.url), 'utf8')
const compiled = ts.transpile(source, { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 })

function setup(t, manualResponse) {
  const api = {}
  const calls = []
  const notifications = []
  const timers = new Set()
  const modules = {
    vue,
    'tdesign-vue-next/es/message': { MessagePlugin: { success: m => notifications.push(m), warning: m => notifications.push(m), error: m => notifications.push(m) } },
    '@/api/chat/index': {
      sendOctoManualReply: async (...args) => {
        calls.push(args)
        return manualResponse || { success: true, data: { message: { id: 'manual' } } }
      },
      relayMessageToOcto: async (...args) => { calls.push(args); return { success: true } },
    },
  }
  vm.runInNewContext(compiled, {
    exports: api,
    require(name) { assert.ok(name in modules); return modules[name] },
    setTimeout(fn) { timers.add(fn); return fn },
    clearTimeout(fn) { timers.delete(fn) },
  })
  const scope = vue.effectScope()
  t.after(() => scope.stop())
  const state = {
    sessionId: vue.ref('a'), canReply: vue.ref(true), messagesList: vue.reactive([]), isReplying: vue.ref(false),
    resolveAssistantMessageId: message => message.assistant_message_id || message.id,
    isAwaitingInput: message => message.run_state === 'awaiting_input',
    scrollToBottom() {},
  }
  const reply = scope.run(() => api.useOctoSessionReply(state))
  const start = async () => {
    state.isReplying.value = true
    state.messagesList.push({ role: 'user', channel: 'web' })
    reply.beginOctoWebTurn(state.messagesList.at(-1))
    await vue.nextTick()
  }
  const finish = async () => {
    state.isReplying.value = false
    await vue.nextTick()
  }
  const runTimers = async () => {
    for (const fn of [...timers]) fn()
    await new Promise(resolve => setImmediate(resolve))
  }
  return { ...state, ...reply, calls, notifications, scope, start, finish, timers, runTimers }
}

const answer = () => ({ id: 'bubble', assistant_message_id: 'message', role: 'assistant', is_completed: true })

test('manual replies retain the quote and file limits, and are not relayed twice', async t => {
  const s = setup(t)
  s.octoManualDraft.value = '  draft  '
  const files = [{ name: 'large', size: 21 * 1024 * 1024 }, ...Array.from({ length: 6 }, (_, i) => ({ name: String(i), size: 100 }))]
  s.onOctoManualFilesPicked({ target: { files } })
  assert.equal(s.octoManualFiles.value.length, 5)
  s.removeOctoManualFile(1)
  await s.handleSendOctoManual()
  assert.deepEqual(s.calls[0].slice(0, 3), ['a', 'draft', true])
  assert.equal(s.calls[0][3].length, 4)
  assert.equal(s.messagesList[0].channel, 'octo_manual')
  await s.handleRelayToOcto(s.messagesList[0])
  assert.equal(s.calls.length, 1)
})

test('auto relay waits for the completed local turn and uses its persisted message ID once', async t => {
  const s = setup(t)
  s.autoRelayToOcto.value = true
  s.messagesList.push(answer())
  await s.start()
  await s.finish()
  assert.equal(s.timers.size, 0)
  await s.start()
  s.messagesList.push(answer())
  assert.equal(s.timers.size, 0)
  await s.finish()
  assert.equal(s.timers.size, 1)
  await s.runTimers()
  assert.deepEqual(s.calls, [['a', 'message', true]])
  assert.equal(s.messagesList.at(-1).channel, 'octo_relayed')
  await s.handleRelayToOcto(s.messagesList.at(-1))
  assert.equal(s.calls.length, 1)
})

for (const [label, invalidate] of [
  ['route change and return', s => { s.sessionId.value = 'b'; s.sessionId.value = 'a' }],
  ['permission removal', s => { s.canReply.value = false }],
  ['component unmount', s => s.scope.stop()],
]) {
  test(label + ' cancels delayed relay and drops local reply data', async t => {
    const s = setup(t)
    s.autoRelayToOcto.value = true
    s.octoManualDraft.value = 'draft'
    await s.start()
    s.messagesList.push(answer())
    await s.finish()
    const stale = [...s.timers][0]
    invalidate(s)
    assert.equal(s.timers.size, 0)
    assert.equal(s.octoManualDraft.value, '')
    assert.equal(s.autoRelayToOcto.value, false)
    s.autoRelayToOcto.value = true
    stale()
    assert.equal(s.calls.length, 0)
  })
}

test('a late manual response cannot mutate a different session or clear its draft', async t => {
  let settle
  const s = setup(t, new Promise(resolve => { settle = resolve }))
  s.octoManualDraft.value = 'first'
  const response = s.handleSendOctoManual()
  s.sessionId.value = 'b'
  s.octoManualDraft.value = 'second'
  settle({ success: true, data: { message: { id: 'late' } } })
  await response
  assert.equal(s.messagesList.length, 0)
  assert.equal(s.octoManualDraft.value, 'second')
  assert.equal(s.notifications.length, 0)
  s.canReply.value = false
  s.messagesList.push(answer())
  await s.handleRelayToOcto(s.messagesList[0])
  await s.handleSendOctoManual()
  assert.equal(s.calls.length, 1)
})

test('a suspended run blocks automatic and explicit relay until its final answer', async t => {
  const s = setup(t)
  s.autoRelayToOcto.value = true
  await s.start()
  s.messagesList.push(answer(), { ...answer(), run_state: 'awaiting_input' })
  await s.finish()
  await s.handleRelayToOcto(s.messagesList.at(-1))
  assert.equal(s.timers.size, 0)
  assert.equal(s.calls.length, 0)
  s.isReplying.value = true
  await vue.nextTick()
  s.messagesList.at(-1).run_state = ''
  await s.finish()
  await s.runTimers()
  assert.deepEqual(s.calls, [['a', 'message', true]])
})
