import assert from 'node:assert/strict'
import test from 'node:test'
import { readFileSync } from 'node:fs'

const source = readFileSync(new URL('./AgentList.vue', import.meta.url), 'utf8')

test('every reserved scope short-circuits before requesting organization agents', () => {
  // RESERVED_SCOPES is the single source of truth for the selector's built-in
  // views. A scope added there but not handled at the watch would fire an
  // organization request for a view that has no organization behind it.
  const reserved = source.match(/const RESERVED_SCOPES = new Set\(\[([^\]]+)\]\)/)
  assert.ok(reserved, 'expected RESERVED_SCOPES')

  const watchStart = source.indexOf('watch(spaceSelection,')
  assert.ok(watchStart >= 0, 'expected a spaceSelection watch')
  const watchBody = source.slice(watchStart, source.indexOf('\n})', watchStart))

  assert.match(
    watchBody,
    /RESERVED_SCOPES\.has\(val\)/,
    'the guard must consult RESERVED_SCOPES rather than naming scopes one by one',
  )
  for (const scope of reserved[1].matchAll(/'([^']+)'/g)) {
    assert.ok(
      !new RegExp(`val === '${scope[1]}'`).test(watchBody),
      `naming "${scope[1]}" individually is what let the other reserved scopes slip through`,
    )
  }
})
