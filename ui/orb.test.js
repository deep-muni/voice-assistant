import assert from 'node:assert/strict'
import { test } from 'node:test'
import { lookOf } from './orb.js'

test('the orb is grey only while Jarvis does not listen', () => {
  assert.equal(lookOf({ mode: 'done', listens: true }), 'listening')
  assert.equal(lookOf({ mode: 'done', listens: false }), 'idle')
  assert.equal(lookOf({ mode: 'idle', paused: true }), 'paused')
  assert.equal(lookOf({ mode: 'speaking', listens: true }), 'speaking')
})
