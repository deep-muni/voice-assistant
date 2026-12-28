import assert from 'node:assert/strict'
import { test } from 'node:test'
import { grouped, pending, summary } from './work.js'

const item = (id, status) => ({ id, status })
const day = [item(1, 'done'), item(2, 'next'), item(3, 'needs-you'), item(4, 'doing'), item(5, 'next')]

test('work that waits for the user is listed first and finished work last', () => {
  assert.deepEqual(grouped(day).map((group) => group.title), ['Needs you', 'Doing now', 'Up next', 'Finished'])
})

test('waiting work keeps the order it was asked for in', () => {
  assert.deepEqual(grouped(day).find((group) => group.status === 'next').items.map(({ id }) => id), [2, 5])
})

test('empty groups are left out', () => {
  assert.deepEqual(grouped([]), [])
})

test('finished work is not pending', () => {
  assert.deepEqual(pending(day).map(({ id }) => id), [2, 3, 4, 5])
})

test('the summary says first whether the user is needed', () => {
  assert.equal(summary(day), '1 needs you, 4 pending')
  assert.equal(summary([item(1, 'needs-you'), item(2, 'needs-you')]), '2 need you, 2 pending')
  assert.equal(summary([item(1, 'doing')]), '1 pending')
  assert.equal(summary([item(1, 'done')]), 'Nothing pending')
})
