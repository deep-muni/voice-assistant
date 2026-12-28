// The panel beside the orb: a question that needs a yes, or the list of work in the background.
import { button, iconButton, make, shape } from './elements.js'

const leaves = 160

/** Returns { element, show(view), isOpen() }. `emptied` is called when it is gone from the page. */
export function panel(does, emptied) {
  const element = make('div', { class: 'panel', hidden: '' })
  let closing

  function show(view) {
    const content = contentOf(view, does)
    const isLeaving = !content && !element.hidden
    element.classList.toggle('leaving', isLeaving)
    element.inert = isLeaving
    if (isLeaving) closing ??= setTimeout(empty, leaves)
    else fill(content)
  }

  function fill(content) {
    clearTimeout(closing)
    closing = undefined
    element.replaceChildren(...content ? [content] : [])
    element.hidden = !content
  }

  // It keeps its content while it fades, but nothing in it can be pressed any more.
  function empty() {
    fill()
    emptied()
  }

  return { element, show, isOpen: () => !element.hidden }
}

function contentOf(view, does) {
  if (view.question) return approval(view.question, does)
  return view.showsList ? workList(view, does) : undefined
}

function approval({ id, ask }, does) {
  return make('section', { class: 'approval', 'data-testid': 'approval', 'aria-label': 'Jarvis needs your yes' },
    make('h2', {}, ask.question),
    make('blockquote', {}, ask.exactly),
    make('p', { class: 'hint' }, 'Say “yes” or “no”. No answer in 45 seconds means no.'),
    make('div', { class: 'choices' },
      button(`no-${id}`, 'No', 'quiet', () => does.answer(id, false)),
      button(`yes-${id}`, ask.yes, 'main', () => does.answer(id, true))))
}

function workList({ running, summary }, does) {
  return make('section', { id: 'work-list', class: 'work', 'data-testid': 'work-list', 'aria-label': 'Work in the background' },
    make('h2', {}, summary),
    make('ul', {}, ...running.map((item) => row(item, does))))
}

function row({ id, title, detail }, does) {
  const what = make('button', { type: 'button', class: 'what', 'data-testid': `open-${id}`, title: 'See what it does', onclick: () => does.open(id) },
    make('strong', {}, title),
    make('span', {}, detail))
  return make('li', { 'data-testid': `work-${id}` }, shape('doing'), what, iconButton(`cancel-${id}`, `Stop: ${title}`, 'stop', () => does.cancel(id)))
}
