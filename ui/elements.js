// Small helpers to make the parts of the page.

const shapes = {
  doing: '<path class="turning" d="M12 5a7 7 0 1 1-6.6 4.6"/>',
  stop: '<rect x="8" y="8" width="8" height="8" rx="1.5" fill="currentColor"/>',
  remove: '<path d="m8 8 8 8m0-8-8 8"/>',
}

export function shape(name) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
  svg.setAttribute('viewBox', '0 0 24 24')
  svg.setAttribute('aria-hidden', 'true')
  svg.innerHTML = shapes[name]
  return svg
}

export function make(tag, attributes = {}, ...children) {
  const element = document.createElement(tag)
  for (const [name, value] of Object.entries(attributes)) {
    if (name === 'onclick') element.addEventListener('click', () => value())
    else element.setAttribute(name, value)
  }
  element.append(...children)
  return element
}

export const button = (testId, text, kind, onclick) => make('button', { type: 'button', class: kind, 'data-testid': testId, onclick }, text)

export const iconButton = (testId, name, icon, onclick) =>
  make('button', { type: 'button', class: 'icon', 'data-testid': testId, 'aria-label': name, title: name, onclick }, shape(icon))
