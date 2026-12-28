import assert from 'node:assert/strict'
import { beforeEach, test } from 'node:test'
import { openPage } from './testing/pretend-browser.js'

const idle = { mode: 'idle', text: '', paused: false, listOpen: false, work: [] }
const orbOnly = { did: 'show', left: 358, top: 258, width: 84, height: 84 }
const everything = { did: 'show', left: 100, top: 50, width: 393, height: 201 }

let page
let told
let program
let opened = 0

// The page connects itself as soon as it is loaded, so each test loads it anew.
beforeEach(async () => {
  page = openPage()
  told = []
  program = Object.assign(new window.EventTarget(), { postMessage: (message) => told.push(message) })
  window.chrome = { webview: program }
  globalThis.ResizeObserver = class { observe() {} }
  page.root.getBoundingClientRect = () => ({ left: 100.4, top: 50.9, width: 392.2, height: 200.5 })
  await import(`./window.js?${++opened}`)
})

const receives = (data) => program.dispatchEvent(Object.assign(new window.Event('message'), { data }))
const areas = () => told.filter(({ did }) => did === 'show')

test('the page says when it is ready, after it showed only the orb', () => {
  assert.deepEqual(told.at(-1), { did: 'ready' })
  page.wait(360)
  assert.deepEqual(areas().at(-1), orbOnly)
})

test('more is shown at once, and less only after the page has closed', () => {
  receives({ ...idle, mode: 'speaking', text: 'Hello.' })
  assert.deepEqual(areas().at(-1), everything)
  receives(idle)
  page.wait(359)
  assert.deepEqual(areas().at(-1), everything)
  page.wait(1)
  assert.deepEqual(areas().at(-1), orbOnly)
})

test('every choice of the user reaches Jarvis', () => {
  const work = [{ id: 'tests', status: 'doing', title: 'Fix the test', detail: '' }]
  const question = { id: 'reply', status: 'needs-you', ask: { question: 'Send?', exactly: 'Hi', yes: 'Send' } }
  receives({ ...idle, mode: 'speaking', text: 'Hello.', listOpen: true, work })
  for (const id of ['stop', 'close', 'orb', 'work-list-toggle', 'open-tests', 'cancel-tests']) page.press(id)
  receives({ ...idle, mode: 'asking', work: [question] })
  for (const id of ['yes-reply', 'no-reply']) page.press(id)
  receives(idle)
  page.type('open Paint')
  page.send()
  page.key('orb', 'ArrowUp')
  assert.deepEqual(told.filter(({ did }) => !['show', 'ready'].includes(did)), [
    { did: 'stop' }, { did: 'close' }, { did: 'listen' }, { did: 'toggleList' }, { did: 'open', id: 'tests' }, { did: 'cancel', id: 'tests' },
    { did: 'answer', id: 'reply', text: 'yes' }, { did: 'answer', id: 'reply', text: 'no' }, { did: 'ask', text: 'open Paint' },
    { did: 'nudge', right: 0, down: -24 },
  ])
})

test('while the orb is dragged only the orb is shown', () => {
  receives({ ...idle, mode: 'speaking', text: 'Hello.' })
  told.length = 0
  page.drag('orb', [10, 10], [40, 10])
  assert.deepEqual(told.slice(0, 4), [{ did: 'grab' }, orbOnly, { did: 'drag' }, { did: 'drop' }])
  page.wait(0)
  assert.deepEqual(told.at(-1), everything)
})

test('a new place turns the bar to the side with room, and a sound does not disturb', () => {
  receives({ right: false, up: false, room: 400 })
  receives({ level: 0.5 })
  assert.equal(page.root.dataset.opens, 'left')
  assert.deepEqual(told.at(-1).did, 'show')
})
