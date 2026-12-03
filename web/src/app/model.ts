import type { Filters } from '../shared/api/filters'
import type { Session } from '../shared/api/schemas'

export interface AppModel {
  readonly filters: Filters
  /** Present while a session replays. `saved` holds the filters to restore on exit. */
  readonly replay: { readonly session: Session; readonly saved: Filters } | null
}
