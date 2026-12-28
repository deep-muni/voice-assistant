// What the list shows: only what goes on in the background. A question to the user is shown by itself.
export const inBackground = (work) => work.filter((item) => item.status !== 'needs-you')

export const summary = (work) => `${work.length} in the background`
