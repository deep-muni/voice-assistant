import assert from 'node:assert/strict'
import { test } from 'node:test'
import { inBackground, summary } from './work.js'

const item = (id, status) => ({ id, status })

test('a question to the user does not count as background work', () => {
  assert.deepEqual(inBackground([item(1, 'needs-you'), item(2, 'doing'), item(3, 'doing')]).map(({ id }) => id), [2, 3])
})

test('the summary says how much goes on', () => {
  assert.equal(summary([item(1, 'doing')]), '1 in the background')
})
