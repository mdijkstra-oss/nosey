import { activityKinds, type ActivityEvent } from '../../shared/activity.ts'
import type { ActivityState } from './tally.ts'

function describe(event: ActivityEvent): string {
  const target = event.target
  if (target === undefined) return `${event.kind} ${event.url}`
  const id = target.id === undefined ? '' : `#${target.id}`
  const name = target.name === undefined ? '' : `[name=${target.name}]`
  return `${event.kind} ${target.tag}${id}${name}`
}

export type View = { show(state: ActivityState): void }

// Shows the last event and the count per kind. It writes text only (never HTML), because target ids and names
// come from the page.
export function createView(root: HTMLElement): View {
  const last = document.createElement('div')
  last.className = 'last'
  last.textContent = 'waiting for activity'
  const counts = document.createElement('dl')
  counts.className = 'counts'
  const values = new Map(
    activityKinds.map((kind) => {
      const name = document.createElement('dt')
      name.textContent = kind
      const value = document.createElement('dd')
      value.textContent = '0'
      counts.append(name, value)
      return [kind, value] as const
    }),
  )
  root.replaceChildren(last, counts)

  return {
    show(state) {
      if (state.last !== null) last.textContent = describe(state.last)
      for (const [kind, value] of values) value.textContent = String(state.counts[kind])
    },
  }
}
