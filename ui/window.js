// Connects the screen to the program that shows it, which passes everything on to Jarvis.
import { mount } from './jarvis.js'

// As wide as the orb, or the open bar, with the shadow around it. Window/Spot.cs relies on where the orb is in it.
const width = { compact: 104, open: 552 }
const shrinking = 340
const program = window.chrome.webview
const tell = (did, more = {}) => program.postMessage({ did, ...more })
const root = document.getElementById('jarvis')
let wanted = width.compact
let shrink
let moving = false

const fit = () => tell('size', { width: wanted, height: Math.ceil(root.getBoundingClientRect().height) })

// The window grows before Jarvis does and shrinks after it, so nothing is cut off on the way. While moving it is small at once.
function compact(isCompact) {
  clearTimeout(shrink)
  wanted = isCompact ? width.compact : width.open
  if (isCompact && !moving) shrink = setTimeout(fit, shrinking)
  else fit()
}

const jarvis = mount(root, {
  ask: (text) => tell('ask', { text }),
  listen: () => tell('listen'),
  stop: () => tell('stop'),
  answer: (id, yes) => tell('answer', { id, text: yes ? 'yes' : 'no' }),
  cancel: (id) => tell('cancel', { id }),
  toggleList: () => tell('toggleList'),
  close: () => tell('close'),
  drag: (stage) => { moving = stage !== 'drop'; tell(stage) },
  nudge: (right, down) => tell('nudge', { right, down }),
  compact,
})

new ResizeObserver(fit).observe(root)
program.addEventListener('message', ({ data }) => {
  if ('level' in data) jarvis.hear(data.level)
  else if ('room' in data) jarvis.place(data)
  else jarvis.show(data)
})
jarvis.show({ mode: 'idle', text: '', paused: false, listOpen: false, work: [] })
tell('ready')
