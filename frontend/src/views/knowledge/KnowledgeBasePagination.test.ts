import assert from 'node:assert/strict'
import test from 'node:test'
import { readFileSync } from 'node:fs'

const source = readFileSync(new URL('./KnowledgeBase.vue', import.meta.url), 'utf8')

function body(name: string) {
  const start = source.indexOf(`const ${name} = `)
  assert.ok(start >= 0, `expected a ${name} definition`)
  const end = source.indexOf('\nconst ', start + 1)
  return source.slice(start, end === -1 ? undefined : end)
}

test('an unfilled viewport keeps paginating until it fills or runs out', () => {
  const scroll = body('handleScroll')
  assert.match(scroll, /fillDocumentViewport\(\)/, 'handleScroll must refill after appending a page')

  const fill = body('fillDocumentViewport')
  assert.match(fill, /scrollHeight <= element\.clientHeight/, 'fill must trigger when content is shorter than the viewport')
  assert.match(fill, /handleScroll\(\)/)
})

test('a page that cannot scroll fills itself once mounted', () => {
  assert.match(
    source,
    /watch\(\[knowledgeScroll, docListLoading, viewMode\], fillDocumentViewport/,
    'a page shorter than the container emits no scroll event, so mounting has to fill it',
  )
})

test('an empty or failed page does not retry without user input', () => {
  const scroll = body('handleScroll')
  assert.match(scroll, /cardList\.value\.length <= previousCount/)
  assert.match(scroll, /page--/, 'rolling the page counter back keeps the next scroll on the same page')
})

test('batch reparse waits without reloading the list', () => {
  const wait = body('applyOptimisticBatchReparse')
  const poll = body('updateStatus')
  for (const step of [wait, poll, body('confirmBatchReparse')]) {
    assert.doesNotMatch(step, /loadKnowledgeFiles/, 'reloading page 1 discards already-loaded pages')
  }
  assert.ok(!source.includes('syncReparseAckFromServer'), 'updateStatus already acknowledges in-flight rows')
  assert.match(wait, /if \(pendingReparseAck\.get\(card\.id\) !== timer\) return/)
  assert.match(wait, /pendingReparseAck\.delete\(card\.id\)/)
  assert.match(poll, /clearReparseAck\(item\.id\)/)
  assert.match(poll, /pendingReparseAck\.has\(item\.id\)/)
})
