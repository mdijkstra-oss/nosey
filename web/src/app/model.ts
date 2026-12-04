import type { Filters } from '../shared/api/filters'
import type { Session } from '@nosey/api'

export interface AppModel {
  readonly filters: Filters
  /** Present while a session replays. `saved` holds the filters to restore on exit. */
  readonly replay: { readonly session: Session; readonly saved: Filters } | null
  /** The session id from the `replay` parameter of the URL, while its session loads. */
  readonly pendingReplay: string | null
}
