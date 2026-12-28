// The screen of Jarvis: the orb, the bar that opens from it, and the panel beside it.
import { iconButton, make } from './elements.js'
import { handle } from './handle.js'
import { orb } from './orb.js'
import { panel as makePanel } from './panel.js'
import { isCompact, viewOf } from './view.js'

const staysWideAfterLeaving = 700
const roomAroundPanel = 60

/**
 * Puts Jarvis into `root` and returns { show(state), hear(level from 0 to 1), place({ right, up, room }) }. Place says
 * to which side of the orb the bar opens, whether the list opens above it, and how much room there is. A state is
 * { mode, text, step, paused, listOpen, work: [{ id, title, detail, status, ask }] }.
 * `does` is told what the user chose: ask, listen, stop, answer, open, cancel, toggleList, closeList, close. It is also told when Jarvis
 * becomes only the orb and when it opens up again: compact(true or false). To move the orb: drag('grab', 'drag' or 'drop',
 * event) and nudge(right, down).
 */
export function mount(root, does) {
  const parts = makeParts(does)
  const panel = makePanel(does, () => fit())
  const light = orb(parts.canvas)
  let current
  let near = false
  let leaving
  let moving = false

  root.classList.add('jarvis')
  root.append(panel.element, parts.dock)
  handle(parts.talk, does, (isMoving) => {
    moving = isMoving
    root.dataset.moving = String(isMoving)
    fit()
  })

  const isFocused = () => document.hasFocus() && root.contains(document.activeElement)

  function fit() {
    const compact = isCompact({ moving, hasWords: Boolean(current.text) || panel.isOpen(), inUse: near || isFocused() })
    if (root.dataset.compact === String(compact)) return
    root.dataset.compact = String(compact)
    does.compact(compact)
  }

  // Whoever turns to something else wants the room back. Only a question, or words that are being typed, stay.
  function leave() {
    near = false
    if (moving) return
    if (!parts.field.value) document.activeElement?.blur()
    if (current.listOpen) does.closeList()
    fit()
  }

  root.addEventListener('pointerenter', () => { clearTimeout(leaving); near = true; fit() })
  root.addEventListener('pointerleave', () => { leaving = setTimeout(leave, staysWideAfterLeaving) })
  root.addEventListener('keydown', (event) => { if (event.key === 'Escape') leave() })
  window.addEventListener('blur', () => { if (!near) leave() })
  root.addEventListener('focusin', () => fit())
  root.addEventListener('focusout', () => setTimeout(fit))

  function place({ right, up, room }) {
    root.dataset.opens = right ? 'right' : 'left'
    root.dataset.panel = up ? 'above' : 'below'
    root.style.setProperty('--room', `${room - roomAroundPanel}px`)
  }

  function show(state) {
    const focused = document.activeElement?.dataset?.testid
    const view = viewOf(state)
    current = state
    root.dataset.mode = state.mode
    root.dataset.look = view.look
    light.look(view.look)
    parts.show(view, state.listOpen)
    panel.show(view)
    // The panel is made anew each time, so what had the focus has to get it back.
    if (focused) root.querySelector(`[data-testid="${CSS.escape(focused)}"]`)?.focus()
    fit()
  }
  return { show, hear: light.hear, place }
}

/** The orb and the bar with what is on it. */
function makeParts(does) {
  const canvas = make('canvas', { width: 128, height: 128, 'aria-hidden': 'true' })
  const talk = make('button', { type: 'button', class: 'orb', 'data-testid': 'orb', 'aria-label': 'Talk to Jarvis', title: 'Press to talk. Drag, or use the arrow keys, to move.' }, canvas)
  const label = make('span', { class: 'label', 'data-testid': 'doing' })
  const text = make('span', { class: 'text', 'data-testid': 'words' })
  const caption = make('p', { class: 'caption', role: 'status' }, label, text)
  const field = make('input', { id: 'request', 'data-testid': 'request', 'aria-label': 'Ask Jarvis', autocomplete: 'off', maxlength: '500' })
  const form = make('form', { class: 'ask' }, field)
  const stop = iconButton('stop', 'Stop', 'stop', does.stop)
  const count = make('button', { type: 'button', class: 'count', 'data-testid': 'work-list-toggle', 'aria-controls': 'work-list', onclick: does.toggleList })
  const close = iconButton('close', 'Close Jarvis', 'remove', does.close)
  close.classList.add('close')
  const badge = make('span', { class: 'badge', 'data-testid': 'work-count', 'aria-hidden': 'true' })
  const bar = make('div', { class: 'bar' }, talk, make('div', { class: 'middle' }, form, caption), stop, count, close)

  form.addEventListener('submit', (event) => {
    event.preventDefault()
    const request = field.value.trim()
    if (request) does.ask(request)
    field.value = ''
  })

  function show(view, listOpen) {
    form.hidden = !view.takesRequests
    caption.hidden = view.takesRequests
    field.placeholder = view.placeholder
    label.textContent = view.label
    text.textContent = view.text
    stop.hidden = !view.canStop
    for (const number of [count, badge]) {
      number.hidden = view.running.length === 0
      number.textContent = String(view.running.length)
    }
    count.setAttribute('aria-expanded', String(listOpen))
    count.setAttribute('aria-label', `Work list: ${view.summary}`)
  }
  return { canvas, talk, field, dock: make('div', { class: 'dock' }, bar, badge), show }
}
