import { activityKinds, type ActivityEvent, type ActivityKind } from '../../shared/activity/activity-event.ts'

export type Counters = Readonly<Record<ActivityKind, number>>

export type Model = {
  readonly last: ActivityEvent | null
  readonly counts: Counters
  /** The last URL seen in this page, used to show in-page navigations. */
  readonly url: string | null
}

export const initialModel: Model = {
  last: null,
  counts: Object.fromEntries(activityKinds.map((kind) => [kind, 0])) as Record<ActivityKind, number>,
  url: null,
}
