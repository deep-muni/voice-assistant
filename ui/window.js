// Connects the screen to the program that shows it, which passes everything on to Jarvis.
import { mount } from './jarvis.js'

const roomAbovePanel = 160
const width = { compact: 112, open: 552 }
const shrinking = 340
const program = window.chrome.webview
const tell = (did, more = {}) => program.postMessage({ did, ...more })
const root = document.getElementById('jarvis')
let wanted = width.compact
let shrink

const fit = () => tell('size', { width: wanted, height: Math.ceil(root.getBoundingClientRect().height) })

// The window grows before Jarvis does and shrinks after it, so nothing is cut off on the way.
function compact(isCompact) {
  clearTimeout(shrink)
  wanted = isCompact ? width.compact : width.open
  if (isCompact) shrink = setTimeout(fit, shrinking)
  else fit()
}

const jarvis = mount(root, {
  ask: (text) => tell('ask', { text }),
  listen: () => tell('listen'),
  stop: () => tell('stop'),
  answer: (id, yes) => tell('answer', { id, text: yes ? 'yes' : 'no' }),
  cancel: (id) => tell('cancel', { id }),
  toggleList: () => tell('toggleList'),
  compact,
})

// The window is as tall as the page, so the panel is measured against the whole screen.
root.style.setProperty('--room', `${window.screen.availHeight - roomAbovePanel}px`)
new ResizeObserver(fit).observe(root)
program.addEventListener('message', ({ data }) => ('level' in data ? jarvis.hear(data.level) : jarvis.show(data)))
jarvis.show({ mode: 'idle', text: '', paused: false, listOpen: false, work: [] })
tell('ready')
