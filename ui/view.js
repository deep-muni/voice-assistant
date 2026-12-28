// Decides what is shown for what Jarvis does. It knows nothing of the page, so it can be tried without one.

const labels = {
  listening: 'Listening',
  working: 'Thinking',
  speaking: 'Speaking',
  asking: 'Waiting for your yes',
  done: 'Jarvis',
  problem: "That didn't work",
}
const canBeStopped = ['listening', 'working', 'speaking', 'asking']
const saysNothing = ['idle', 'asking'] // The panel already shows the question.

/** Which look of the orb fits the state. Grey is only for when Jarvis does not listen. */
export function lookOf({ mode, paused, listens }) {
  if (mode === 'done') return listens ? 'listening' : 'idle'
  return mode === 'idle' && paused ? 'paused' : mode
}

/** What the list and its number show: only what goes on in the background. A question to the user is shown by itself. */
const inBackground = (work) => work.filter((item) => item.status !== 'needs-you')

export function viewOf(state) {
  const running = inBackground(state.work)
  const question = state.work.find((item) => item.status === 'needs-you')
  return {
    look: lookOf(state),
    takesRequests: state.mode === 'idle',
    placeholder: state.paused ? 'In a call. Type here' : 'Say “Jarvis” or type',
    label: state.step ?? labels[state.mode] ?? '',
    text: saysNothing.includes(state.mode) ? '' : state.text,
    canStop: canBeStopped.includes(state.mode),
    running,
    summary: `${running.length} in the background`,
    question,
    showsList: !question && state.listOpen,
  }
}

/** Whether only the orb is shown. */
export const isCompact = ({ moving, hasWords, inUse }) => moving || !(hasWords || inUse)
