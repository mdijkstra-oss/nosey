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

// The reply crosses a message boundary, so its shape is checked before the popup shows it.
export function isActivityState(raw: unknown): raw is ActivityState {
  if (typeof raw !== 'object' || raw === null) return false
  const { last, counts } = raw as Record<string, unknown>
  if (typeof counts !== 'object' || counts === null) return false
  if (typeof last !== 'object') return false
  return activityKinds.every((kind) => typeof (counts as Record<string, unknown>)[kind] === 'number')
}
