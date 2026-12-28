import assert from 'node:assert/strict'
import { beforeEach, test } from 'node:test'
import { mount } from './jarvis.js'
import { openPage } from './testing/pretend-browser.js'

const question = { id: 'reply', status: 'needs-you', title: 'Reply', ask: { question: 'Send this?', exactly: 'Running <b>late</b>.', yes: 'Send' } }
const tests = { id: 'tests', status: 'doing', title: 'Fix the login test', detail: 'Since 4:12 PM' }
const review = { id: 'review', status: 'doing', title: 'Review the change', detail: 'Since 4:20 PM' }

let page
let jarvis
let chosen
let state

/** Keeps the list open or closed, as the real Jarvis does. */
function show(change) {
  state = { mode: 'idle', text: '', paused: false, listOpen: false, work: [], ...change }
  jarvis.show(state)
}

beforeEach(() => {
  page = openPage()
  chosen = []
  const note = (name) => (...what) => { chosen.push([name, ...what].join(' ')) }
  const names = ['ask', 'listen', 'stop', 'answer', 'open', 'cancel', 'close', 'compact', 'nudge']
  jarvis = mount(page.root, {
    ...Object.fromEntries(names.map((name) => [name, note(name)])),
    drag: (stage, event) => chosen.push(`${stage} ${event.clientX},${event.clientY}`),
    toggleList: () => show({ ...state, listOpen: !state.listOpen }),
    closeList: () => { chosen.push('closeList'); show({ ...state, listOpen: false }) },
  })
  show({})
  chosen = []
})

const onlyOrb = () => page.root.dataset.compact === 'true'

test('in standby there is only the orb', () => {
  assert.equal(onlyOrb(), true)
  assert.equal(page.sees('work-count'), false)
  assert.equal(page.sees('stop'), false)
})

test('what Jarvis says is shown and can be stopped', () => {
  show({ mode: 'speaking', text: 'VS Code is open.' })
  assert.equal(onlyOrb(), false)
  assert.equal(page.words('words'), 'VS Code is open.')
  assert.equal(page.words('doing'), 'Speaking')
  page.press('stop')
  assert.deepEqual(chosen, ['compact false', 'stop'])
})

test('pressing the orb lets the user talk', () => {
  page.press('orb')
  assert.deepEqual(chosen, ['listen'])
})

test('Jarvis can be closed', () => {
  page.pointAt()
  page.press('close')
  assert.equal(chosen.at(-1), 'close')
})

test('the number of background tasks is shown only while there are any', () => {
  show({ work: [tests, review] })
  assert.equal(page.sees('work-count'), true)
  assert.equal(page.words('work-count'), '2')
  show({ work: [question] })
  assert.equal(page.sees('work-count'), false)
})

test('a background task can be opened and stopped from the list', () => {
  show({ work: [tests, review] })
  page.press('work-list-toggle')
  page.press('open-tests')
  page.press('cancel-review')
  assert.deepEqual(chosen.filter((what) => !what.startsWith('compact')), ['open tests', 'cancel review'])
})

test('a finished task leaves the open list', () => {
  show({ listOpen: true, work: [tests, review] })
  show({ listOpen: true, work: [review] })
  assert.equal(page.sees('work-tests'), false)
  assert.equal(page.sees('work-review'), true)
})

test('pressing the number again closes the list and leaves only the orb', () => {
  show({ work: [tests] })
  page.press('work-list-toggle')
  assert.equal(page.sees('work-list'), true)
  page.press('work-list-toggle')
  page.wait(160)
  assert.equal(page.sees('work-list'), false)
  assert.equal(onlyOrb(), true)
})

test('a list that is closing can not be pressed any more, and opens again when asked', () => {
  show({ listOpen: true, work: [tests] })
  show({ listOpen: false, work: [tests] })
  assert.throws(() => page.press('cancel-tests'))
  show({ listOpen: true, work: [tests] })
  page.wait(1000)
  page.press('cancel-tests')
  assert.equal(chosen.at(-1), 'cancel tests')
})

test('looking away collapses everything after a moment', () => {
  page.pointAt()
  show({ listOpen: true, work: [tests] })
  page.lookAway()
  page.wait(699)
  assert.equal(page.sees('work-list'), true)
  page.wait(1)
  page.wait(160)
  assert.equal(page.sees('work-list'), false)
  assert.equal(onlyOrb(), true)
})

test('coming back in time keeps it open', () => {
  page.pointAt()
  page.lookAway()
  page.wait(600)
  page.pointAt()
  page.wait(5000)
  assert.equal(onlyOrb(), false)
})

test('clicking another window or pressing Escape closes the list', () => {
  for (const away of [() => page.clickElsewhere(), () => page.key('orb', 'Escape')]) {
    show({ listOpen: true, work: [tests] })
    away()
    page.wait(160)
    assert.equal(page.sees('work-list'), false)
  }
})

test('a question shows exactly what would happen, as plain text', () => {
  show({ mode: 'asking', text: 'Send this?', work: [question, tests] })
  assert.match(page.words('approval'), /Send this\?Running <b>late<\/b>\./)
  assert.equal(page.find('approval').querySelector('b'), null)
  assert.equal(page.words('words'), '')
})

test('a question can be answered with yes or no', () => {
  show({ mode: 'asking', work: [question] })
  page.press('yes-reply')
  page.press('no-reply')
  assert.deepEqual(chosen.slice(-2), ['answer reply true', 'answer reply false'])
})

test('a question stays when the user looks away', () => {
  page.pointAt()
  show({ mode: 'asking', work: [question] })
  page.lookAway()
  page.wait(10000)
  assert.equal(page.sees('approval'), true)
})

test('a typed request is sent once, without the space around it', () => {
  page.type('  open Paint ')
  page.send()
  page.send()
  assert.deepEqual(chosen.filter((what) => what.startsWith('ask')), ['ask open Paint'])
})

test('words that are being typed stay when the user looks away', () => {
  page.type('open Pai')
  page.pointAt()
  page.lookAway()
  page.wait(700)
  assert.equal(document.activeElement, page.find('request'))
  assert.equal(page.find('request').value, 'open Pai')
})

test('what has the focus keeps it when the list changes', () => {
  show({ listOpen: true, work: [tests, review] })
  page.find('cancel-review').focus()
  show({ listOpen: true, work: [review] })
  assert.equal(document.activeElement, page.find('cancel-review'))
})

test('dragging moves the orb and does not count as a press', () => {
  page.drag('orb', [10, 10], [30, 10], [50, 20])
  assert.deepEqual(chosen.filter((what) => !what.startsWith('compact')), ['grab 30,10', 'drag 30,10', 'drag 50,20', 'drop 50,20'])
  page.wait(0)
  page.press('orb')
  assert.equal(chosen.at(-1), 'listen')
})

test('only the left mouse button moves the orb', () => {
  page.dragWith(2, 'orb', [10, 10], [50, 20])
  assert.deepEqual(chosen, [])
})

test('a hand that shakes a little still presses', () => {
  page.drag('orb', [10, 10], [13, 13])
  assert.deepEqual(chosen, ['listen'])
})

test('the arrow keys move the orb', () => {
  page.key('orb', 'ArrowLeft')
  page.key('orb', 'ArrowDown')
  page.key('orb', 'a')
  assert.deepEqual(chosen, ['nudge -24 0', 'nudge 0 24'])
})

test('the bar opens to the side with room', () => {
  jarvis.place({ right: false, up: true, room: 500 })
  assert.deepEqual([page.root.dataset.opens, page.root.dataset.panel, page.root.style.getPropertyValue('--room')], ['left', 'above', '440px'])
  jarvis.place({ right: true, up: false, room: 500 })
  assert.deepEqual([page.root.dataset.opens, page.root.dataset.panel], ['right', 'below'])
})
