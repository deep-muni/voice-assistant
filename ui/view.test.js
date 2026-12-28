import assert from 'node:assert/strict'
import { test } from 'node:test'
import { isCompact, viewOf } from './view.js'

const item = (id, status) => ({ id, status })
const view = (state) => viewOf({ mode: 'idle', text: '', work: [], ...state })

test('the orb is grey only while Jarvis does not listen', () => {
  assert.equal(view({ mode: 'done', listens: true }).look, 'listening')
  assert.equal(view({ mode: 'done', listens: false }).look, 'idle')
  assert.equal(view({ mode: 'idle', paused: true }).look, 'paused')
  assert.equal(view({ mode: 'speaking', listens: true }).look, 'speaking')
})

test('without work there is no list, even when it was open', () => {
  assert.deepEqual(view({}).running, [])
  assert.equal(view({}).question, undefined)
  assert.equal(view({}).summary, '0 in the background')
})

test('a question to the user does not count as background work', () => {
  const { running, question, summary } = view({ work: [item(1, 'needs-you'), item(2, 'doing'), item(3, 'doing')] })
  assert.deepEqual(running.map(({ id }) => id), [2, 3])
  assert.equal(question.id, 1)
  assert.equal(summary, '2 in the background')
})

test('a question comes before the work list', () => {
  assert.equal(view({ listOpen: true, work: [item(2, 'doing')] }).showsList, true)
  assert.equal(view({ listOpen: true, work: [item(1, 'needs-you'), item(2, 'doing')] }).showsList, false)
})

test('only what goes on can be stopped', () => {
  const stoppable = ['idle', 'listening', 'working', 'speaking', 'asking', 'done', 'problem'].filter((mode) => view({ mode }).canStop)
  assert.deepEqual(stoppable, ['listening', 'working', 'speaking', 'asking'])
})

test('a request can be typed only while nothing else goes on', () => {
  assert.equal(view({ mode: 'idle' }).takesRequests, true)
  assert.equal(view({ mode: 'speaking' }).takesRequests, false)
  assert.equal(view({ paused: true }).placeholder, 'In a call. Type here')
})

test('the step of longer work is shown in place of what Jarvis does', () => {
  assert.equal(view({ mode: 'working' }).label, 'Thinking')
  assert.equal(view({ mode: 'working', step: 'Step 2 of 3' }).label, 'Step 2 of 3')
})

test('only the orb is shown when nobody needs more, and while it moves', () => {
  assert.equal(isCompact({ moving: false, hasWords: false, inUse: false }), true)
  assert.equal(isCompact({ moving: false, hasWords: true, inUse: false }), false)
  assert.equal(isCompact({ moving: false, hasWords: false, inUse: true }), false)
  assert.equal(isCompact({ moving: true, hasWords: true, inUse: true }), true)
})
