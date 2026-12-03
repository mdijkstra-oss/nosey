import type { ActivityEvent } from '../../shared/activity/activity-event.ts'

export type Msg =
  | { readonly type: 'activity_captured'; readonly event: ActivityEvent }
  | { readonly type: 'url_observed'; readonly id: string; readonly url: string; readonly at: string }
