import { lookOf, orb } from './orb.js'
import { grouped, summary } from './work.js'

const shapes = {
  next: '<circle cx="12" cy="12" r="3"/>',
  doing: '<path class="turning" d="M12 5a7 7 0 1 1-6.6 4.6"/>',
  stop: '<rect x="8" y="8" width="8" height="8" rx="1.5" fill="currentColor"/>',
  remove: '<path d="m8 8 8 8m0-8-8 8"/>',
}

const labels = {
  listening: 'Listening',
  working: 'Thinking',
  speaking: 'Speaking',
  asking: 'Waiting for your yes',
  done: 'Jarvis',
  problem: "That didn't work",
}
const staysWideAfterLeaving = 700
const dragStarts = 5
const keyStep = 24
const arrows = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }
const roomAroundPanel = 60
const panelLeaves = 160

function shape(name) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
  svg.setAttribute('viewBox', '0 0 24 24')
  svg.setAttribute('aria-hidden', 'true')
  svg.innerHTML = shapes[name]
  return svg
}

function make(tag, attributes = {}, ...children) {
  const element = document.createElement(tag)
  for (const [name, value] of Object.entries(attributes)) {
    if (name === 'onclick') element.addEventListener('click', value)
    else element.setAttribute(name, value)
  }
  element.append(...children.filter((child) => child !== null))
  return element
}

const button = (testId, text, kind, onclick) => make('button', { type: 'button', class: kind, 'data-testid': testId, onclick }, text)

function iconButton(testId, name, icon, onclick) {
  const made = make('button', { type: 'button', class: 'icon', 'data-testid': testId, 'aria-label': name, title: name, onclick })
  made.append(shape(icon))
  return made
}

/**
 * Puts Jarvis into `root` and returns { show(state), hear(level from 0 to 1), place({ right, up, room }) }. Place says
 * to which side of the orb the bar opens, whether the list opens above it, and how much room there is. A state is
 * { mode, text, step, paused, listOpen, work: [{ id, title, detail, status, steps, ask }] }.
 * `does` is told what the user chose: ask, listen, stop, answer, cancel, toggleList, close. It is also told when Jarvis
 * becomes only the orb and when it opens up again: compact(true or false). To move the orb: drag('grab', 'drag' or 'drop',
 * event) and nudge(right, down).
 */
export function mount(root, does) {
  const canvas = make('canvas', { width: 128, height: 128, 'aria-hidden': 'true' })
  const panel = make('div', { class: 'panel', hidden: '' })
  const talk = make('button', { type: 'button', class: 'orb', 'data-testid': 'orb', 'aria-label': 'Talk to Jarvis', title: 'Press to talk. Drag, or use the arrow keys, to move.' }, canvas)
  const label = make('span', { class: 'label' })
  const text = make('span', { class: 'text' })
  const caption = make('p', { class: 'caption', role: 'status' }, label, text)
  const field = make('input', { id: 'request', 'data-testid': 'request', 'aria-label': 'Ask Jarvis', autocomplete: 'off', maxlength: '500' })
  const form = make('form', { class: 'ask' }, field)
  const stop = iconButton('stop', 'Stop', 'stop', does.stop)
  const count = make('button', { type: 'button', class: 'count', 'data-testid': 'work-list-toggle', 'aria-controls': 'work-list', onclick: does.toggleList })
  const close = iconButton('close', 'Close Jarvis', 'remove', does.close)
  close.classList.add('close')
  const bar = make('div', { class: 'bar' }, talk, make('div', { class: 'middle' }, form, caption), stop, count, close)
  const badge = make('span', { class: 'badge', 'aria-hidden': 'true' })
  const light = orb(canvas)
  let current
  let near = false
  let leaving
  let closingPanel
  let held
  let moving = false

  form.addEventListener('submit', (event) => {
    event.preventDefault()
    const request = field.value.trim()
    if (request) does.ask(request)
    field.value = ''
  })
  root.classList.add('jarvis')
  root.append(panel, make('div', { class: 'dock' }, bar, badge))

  function fit() {
    const inUse = near || (document.hasFocus() && root.contains(document.activeElement))
    const hasWords = Boolean(current.text) || !panel.hidden
    const compact = moving || (!hasWords && !inUse)
    if (root.dataset.compact === String(compact)) return
    root.dataset.compact = String(compact)
    does.compact(compact)
  }

  root.addEventListener('pointerenter', () => { clearTimeout(leaving); near = true; fit() })
  root.addEventListener('pointerleave', () => { leaving = setTimeout(() => { near = false; fit() }, staysWideAfterLeaving) })
  root.addEventListener('focusin', () => fit())
  root.addEventListener('focusout', () => setTimeout(fit))

  // An emptied panel keeps its content while it fades, but nothing in it can be pressed any more.
  function fill(content) {
    const isLeaving = content.length === 0 && !panel.hidden
    panel.classList.toggle('leaving', isLeaving)
    panel.inert = isLeaving
    if (isLeaving) {
      closingPanel ??= setTimeout(empty, panelLeaves)
      return
    }
    clearTimeout(closingPanel)
    closingPanel = undefined
    panel.replaceChildren(...content)
    panel.hidden = content.length === 0
  }

  function empty() {
    closingPanel = undefined
    panel.hidden = true
    panel.replaceChildren()
    fit()
  }

  function moves(isMoving) {
    moving = isMoving
    root.dataset.moving = String(isMoving)
    fit()
  }

  talk.addEventListener('pointerdown', (event) => {
    if (event.button !== 0) return
    held = { x: event.clientX, y: event.clientY }
    talk.setPointerCapture(event.pointerId)
  })
  talk.addEventListener('pointermove', (event) => {
    if (!held) return
    if (!moving) {
      if (Math.hypot(event.clientX - held.x, event.clientY - held.y) < dragStarts) return
      does.drag('grab', event)
      moves(true)
    }
    does.drag('drag', event)
  })
  // A press that moved the orb is not a press to talk.
  talk.addEventListener('lostpointercapture', (event) => {
    held = undefined
    if (!moving) return
    does.drag('drop', event)
    talk.blur()
    setTimeout(() => moves(false))
  })
  talk.addEventListener('click', () => { if (!moving) does.listen() })
  talk.addEventListener('keydown', (event) => {
    const arrow = arrows[event.key]
    if (!arrow) return
    event.preventDefault()
    does.nudge(arrow[0] * keyStep, arrow[1] * keyStep)
  })

  function place({ right, up, room }) {
    root.dataset.opens = right ? 'right' : 'left'
    root.dataset.panel = up ? 'above' : 'below'
    root.style.setProperty('--room', `${room - roomAroundPanel}px`)
  }

  function show(state) {
    const focused = document.activeElement?.dataset?.testid
    const idle = state.mode === 'idle'
    current = state
    root.dataset.mode = state.mode
    const look = lookOf(state)
    root.dataset.look = look
    light.look(look)
    form.hidden = !idle
    caption.hidden = idle
    field.placeholder = state.paused ? 'In a call. Type here' : 'Say “Jarvis” or type'
    label.textContent = state.step ?? labels[state.mode] ?? ''
    // The panel already shows the question.
    text.textContent = idle || state.mode === 'asking' ? '' : state.text
    stop.hidden = !['listening', 'working', 'speaking', 'asking'].includes(state.mode)
    count.hidden = state.work.length === 0
    badge.hidden = count.hidden
    for (const number of [count, badge]) number.textContent = String(state.work.length)
    count.setAttribute('aria-expanded', String(state.listOpen))
    count.setAttribute('aria-label', `Work list: ${summary(state.work)}`)
    fill(state.listOpen ? [workList(state.work, does)] : asks(state.work, does))
    if (focused) root.querySelector(`[data-testid="${CSS.escape(focused)}"]`)?.focus()
    fit()
  }
  return { show, hear: light.hear, place }
}

const asks = (work, does) => work.filter((item) => item.status === 'needs-you').slice(0, 1).map((item) => approval(item, does))

function approval(item, does) {
  return make('section', { class: 'approval', 'aria-label': 'Jarvis needs your yes' },
    make('h2', {}, item.ask.question),
    make('blockquote', {}, item.ask.exactly),
    make('p', { class: 'hint' }, 'Say “yes” or “no”. No answer in 45 seconds means no.'),
    make('div', { class: 'choices' },
      button(`no-${item.id}`, 'No', 'quiet', () => does.answer(item.id, false)),
      button(`yes-${item.id}`, item.ask.yes, 'main', () => does.answer(item.id, true))))
}

function workList(work, does) {
  const lists = grouped(work).map((group) => make('section', { class: group.status },
    make('h3', {}, group.title),
    make('ul', {}, ...group.items.map((item) => row(item, does)))))
  return make('section', { id: 'work-list', class: 'work', 'aria-label': 'Work list' },
    make('h2', {}, summary(work)), ...lists)
}

function row(item, does) {
  if (item.status === 'needs-you') return make('li', { class: 'asks' }, approval(item, does))
  return make('li', { 'data-testid': `work-${item.id}` },
    shape(item.status),
    make('div', { class: 'what' },
      make('strong', {}, item.title),
      make('span', {}, item.detail),
      item.steps ? stepsOf(item) : null),
    cancel(item, does))
}

function stepsOf(item) {
  const done = item.steps.filter((step) => step.done).length
  return make('ol', { class: 'steps', 'aria-label': `${done} of ${item.steps.length} steps done` },
    ...item.steps.map((step) => make('li', step.done ? { class: 'finished' } : {}, step.text)))
}

function cancel(item, does) {
  const [name, icon] = item.status === 'doing' ? ['Stop', 'stop'] : ['Remove', 'remove']
  return iconButton(`cancel-${item.id}`, `${name}: ${item.title}`, icon, () => does.cancel(item.id))
}
