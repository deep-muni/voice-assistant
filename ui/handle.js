// Makes the orb a handle: a press talks, a drag or the arrow keys move it.

const dragStarts = 5
const keyStep = 24
const arrows = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }

/** `moves` is told true when the orb starts to move and false when it lies still again. */
export function handle(orb, does, moves) {
  let held
  let moving = false

  function start(event) {
    does.drag('grab', event)
    moving = true
    moves(true)
  }

  function rest() {
    moving = false
    moves(false)
  }

  const isFar = (event) => Math.hypot(event.clientX - held.x, event.clientY - held.y) >= dragStarts

  orb.addEventListener('pointerdown', (event) => {
    if (event.button !== 0) return
    held = { x: event.clientX, y: event.clientY }
    orb.setPointerCapture(event.pointerId)
  })
  orb.addEventListener('pointermove', (event) => {
    if (!held) return
    if (!moving && isFar(event)) start(event)
    if (moving) does.drag('drag', event)
  })
  orb.addEventListener('lostpointercapture', (event) => {
    held = undefined
    if (!moving) return
    does.drag('drop', event)
    orb.blur()
    // The click that ends a drag comes only after this.
    setTimeout(rest)
  })
  orb.addEventListener('click', () => { if (!moving) does.listen() })
  orb.addEventListener('keydown', (event) => {
    const arrow = arrows[event.key]
    if (!arrow) return
    event.preventDefault()
    does.nudge(arrow[0] * keyStep, arrow[1] * keyStep)
  })
}
