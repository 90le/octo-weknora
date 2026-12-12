import assert from 'node:assert/strict'
import test from 'node:test'
import { effectScope, ref } from 'vue'
import { useSessionGrants } from './useSessionGrants.ts'

function setup(t) {
  const session = ref()
  const requests = []
  const revocations = []
  const notices = []
  const scope = effectScope()
  t.after(() => scope.stop())
  const state = scope.run(() => useSessionGrants(() => session.value, {
    list: () => new Promise((resolve, reject) => requests.push({ resolve, reject })),
    revoke: id => new Promise(resolve => revocations.push({ id, resolve })),
    onLoadError: () => notices.push('load error'),
    onRevokeError: () => notices.push('revoke error'),
    onRevoked: () => notices.push('revoked'),
  }))
  return { ...state, session, requests, revocations, notices }
}

const grant = (id, scope_id) => ({ id, scope: 'session', scope_id })

test('late grant results never replace the current conversation or clear its loading state', async t => {
  const s = setup(t)
  s.session.value = 'first'
  s.session.value = 'second'
  s.requests[0].resolve([grant('a', 'first')])
  await Promise.resolve()
  assert.equal(s.grantsLoading.value, true)
  assert.deepEqual(s.grants.value, [])
  s.requests[1].resolve([grant('a', 'first'), grant('b', 'second')])
  await Promise.resolve()
  assert.deepEqual(s.grants.value, [grant('b', 'second')])
  await s.revokeGrant(grant('a', 'first'))
  assert.equal(s.revocations.length, 0)
})

test('closing and reopening the same menu discards earlier errors and revocation notices', async t => {
  const s = setup(t)
  s.session.value = 'session'
  s.session.value = undefined
  s.session.value = 'session'
  s.requests[0].reject(new Error('stale'))
  s.requests[1].resolve([grant('a', 'session')])
  await Promise.resolve()
  const pending = s.revokeGrant(s.grants.value[0])
  assert.equal(s.revocations[0].id, 'a')
  s.session.value = 'next'
  s.requests[2].resolve([grant('b', 'next')])
  s.revocations[0].resolve()
  await pending
  assert.deepEqual(s.notices, [])
  assert.deepEqual(s.grants.value, [grant('b', 'next')])
  const current = s.revokeGrant(s.grants.value[0])
  s.revocations[1].resolve()
  await current
  assert.deepEqual(s.grants.value, [])
  assert.deepEqual(s.notices, ['revoked'])
})
