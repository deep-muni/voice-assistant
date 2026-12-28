// Connects the screen to the program that shows it, which passes everything on to Jarvis.
import { mount } from './jarvis.js'

// From the middle of the orb, which is the middle of the page, to the edges of what is shown when there is only the orb.
const aroundOrb = 42
const shrinking = 360
const program = window.chrome.webview
const tell = (did, more = {}) => program.postMessage({ did, ...more })
const root = document.getElementById('jarvis')
let onlyOrb = true
let shrink
let moving = false

const orbOnly = () => ({ left: innerWidth / 2 - aroundOrb, top: innerHeight / 2 - aroundOrb, width: 2 * aroundOrb, height: 2 * aroundOrb })

// Everything outside the shown part belongs to the windows behind Jarvis, also for the mouse.
function reveal() {
  const { left, top, width, height } = onlyOrb ? orbOnly() : root.getBoundingClientRect()
  tell('show', { left: Math.floor(left), top: Math.floor(top), width: Math.ceil(width), height: Math.ceil(height) })
}

// More is shown before Jarvis opens and less only after it closed, so nothing is cut off on the way.
function compact(isCompact) {
  clearTimeout(shrink)
  const settle = () => { onlyOrb = isCompact; reveal() }
  if (isCompact && !moving) shrink = setTimeout(settle, shrinking)
  else settle()
}

const jarvis = mount(root, {
  ask: (text) => tell('ask', { text }),
  listen: () => tell('listen'),
  stop: () => tell('stop'),
  answer: (id, yes) => tell('answer', { id, text: yes ? 'yes' : 'no' }),
  open: (id) => tell('open', { id }),
  cancel: (id) => tell('cancel', { id }),
  toggleList: () => tell('toggleList'),
  closeList: () => tell('closeList'),
  close: () => tell('close'),
  drag: (stage) => { moving = stage !== 'drop'; tell(stage) },
  nudge: (right, down) => tell('nudge', { right, down }),
  compact,
})

new ResizeObserver(reveal).observe(root)
program.addEventListener('message', ({ data }) => {
  if ('level' in data) jarvis.hear(data.level)
  else if ('room' in data) { jarvis.place(data); reveal() }
  else jarvis.show(data)
})
jarvis.show({ mode: 'idle', text: '', paused: false, listOpen: false, work: [] })
reveal()
tell('ready')
