// A browser page in memory for the tests, with what a person can do on it.
import { mock } from 'node:test'
import { JSDOM, VirtualConsole } from 'jsdom'

/** Opens an empty page and stops the clock, which `wait` moves on. */
export function openPage() {
  mock.timers.reset()
  mock.timers.enable({ apis: ['setTimeout'] })
  // Without a console it does not complain that it can't draw.
  const { window } = new JSDOM('<!DOCTYPE html><div id="jarvis"></div>', { url: 'https://jarvis.example/', virtualConsole: new VirtualConsole() })
  window.HTMLElement.prototype.setPointerCapture = () => {}
  Object.assign(globalThis, { window, document: window.document, innerWidth: 800, innerHeight: 600, CSS: { escape: (text) => text } })

  const root = document.getElementById('jarvis')
  const find = (id) => root.querySelector(`[data-testid="${id}"]`)
  const pointer = (type, element, [clientX, clientY] = [0, 0], more = {}) => element.dispatchEvent(new window.PointerEvent(type, { bubbles: true, cancelable: true, clientX, clientY, pointerId: 1, ...more }))

  return {
    root,
    find,
    wait: (time) => mock.timers.tick(time),
    /** Hidden with everything around it, or not there at all. */
    sees: (id) => Boolean(find(id)) && !find(id).closest('[hidden]'),
    words: (id) => find(id).textContent,
    press(id) {
      if (find(id).closest('[hidden]') || root.querySelector('.panel').inert && find(id).closest('.panel')) throw new Error(`${id} can't be pressed`)
      find(id).click()
    },
    pointAt: () => root.dispatchEvent(new window.PointerEvent('pointerenter')),
    lookAway: () => root.dispatchEvent(new window.PointerEvent('pointerleave')),
    clickElsewhere: () => window.dispatchEvent(new window.Event('blur')),
    key: (id, key) => find(id).dispatchEvent(new window.KeyboardEvent('keydown', { key, bubbles: true, cancelable: true })),
    type(words) { find('request').focus(); find('request').value = words },
    send: () => find('request').form.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true })),
    /** The browser also reports a click when a drag ends. */
    drag(id, ...places) {
      this.dragWith(0, id, ...places)
      find(id).click()
    },
    dragWith(button, id, ...places) {
      pointer('pointerdown', find(id), places[0], { button })
      for (const place of places.slice(1)) pointer('pointermove', find(id), place)
      pointer('lostpointercapture', find(id), places.at(-1))
    },
  }
}
