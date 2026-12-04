import { activityKinds, type ActivityEvent, type ActivityKind } from '../../shared/activity.ts'

export type ActivityState = {
  readonly last: ActivityEvent | null
  readonly counts: Readonly<Record<ActivityKind, number>>
}

export function emptyState(): ActivityState {
  return { last: null, counts: Object.fromEntries(activityKinds.map((kind) => [kind, 0])) as Record<ActivityKind, number> }
}

export function add(state: ActivityState, event: ActivityEvent): ActivityState {
  return { last: event, counts: { ...state.counts, [event.kind]: state.counts[event.kind] + 1 } }
}

/** The session state from before this page, plus what this page saw while it waited for it. */
export function merge(before: ActivityState, here: ActivityState): ActivityState {
  const counts = Object.fromEntries(activityKinds.map((kind) => [kind, before.counts[kind] + here.counts[kind]]))
  return { last: here.last ?? before.last, counts: counts as Record<ActivityKind, number> }
}

// The reply crosses a message boundary, so its shape is checked before the overlay shows it.
export function isActivityState(raw: unknown): raw is ActivityState {
  if (typeof raw !== 'object' || raw === null) return false
  const { last, counts } = raw as Record<string, unknown>
  if (typeof counts !== 'object' || counts === null) return false
  if (typeof last !== 'object') return false
  return activityKinds.every((kind) => typeof (counts as Record<string, unknown>)[kind] === 'number')
}
