// What Jarvis has to do, sorted the way a person needs it: what waits for them comes first.
export const groups = [
  { status: 'needs-you', title: 'Needs you' },
  { status: 'doing', title: 'Doing now' },
  { status: 'next', title: 'Up next' },
  { status: 'done', title: 'Finished' },
]

export function grouped(work) {
  return groups
    .map((group) => ({ ...group, items: work.filter((item) => item.status === group.status) }))
    .filter((group) => group.items.length > 0)
}

export const pending = (work) => work.filter((item) => item.status !== 'done')

export function summary(work) {
  const waiting = work.filter((item) => item.status === 'needs-you').length
  const open = pending(work).length
  if (waiting > 0) return `${waiting} ${waiting === 1 ? 'needs' : 'need'} you, ${open} pending`
  return open > 0 ? `${open} pending` : 'Nothing pending'
}
