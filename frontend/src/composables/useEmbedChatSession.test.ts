import assert from 'node:assert/strict'
import test from 'node:test'
import { readFileSync } from 'node:fs'

const session = readFileSync(new URL('./useEmbedChatSession.ts', import.meta.url), 'utf8')

test('save-to-knowledge-base reads the user query without the host context block', () => {
  const getUserQuery = session.match(/const getUserQuery = \(index: number\) => \{([\s\S]*?)\n  \}/)?.[1]

  assert.ok(getUserQuery, 'expected a getUserQuery helper in the embed session')
  assert.match(getUserQuery, /stripHostContextFromQuery\(String\(previous\.content \|\| ''\)\)/)
})
