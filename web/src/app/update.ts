import { emptyFilters, filtersEqual, toggleFilter, type Filters } from '../shared/api/filters'
import { assertNever } from '../shared/elm/types'
import type { AppModel } from './model'
import type { AppEffect, AppMsg } from './msg'
import { filtersFromSearch, searchFromFilters } from './url'

type Result = readonly [AppModel, readonly AppEffect[]]

export function init(search: string): Result {
  return [{ filters: filtersFromSearch(search), replay: null }, []]
}

/** Moves to a new view: the filters and the replay. A new view gets a history entry, an equal one does not. */
function navigate(model: AppModel, filters: Filters, replay: AppModel['replay']): Result {
  const next: AppModel = { filters, replay }
  return filtersEqual(model.filters, filters) ? [next, []] : [next, [{ type: 'PushUrl', search: searchFromFilters(filters) }]]
}

export function update(model: AppModel, msg: AppMsg): Result {
  switch (msg.type) {
    case 'FacetToggled':
      // The replay owns the session filter; the sidebar is read-only until the user leaves the replay.
      if (model.replay !== null) return [model, []]
      return navigate(model, toggleFilter(model.filters, msg.selection), null)

    case 'FiltersCleared':
      if (model.replay !== null) return [model, []]
      return navigate(model, emptyFilters, null)

    case 'ReplayRequested': {
      // A stale session lost its end: it gets no new event, so it can replay.
      if (msg.session.status === 'live') return [model, []]
      // A second replay from inside a replay keeps the filters from before the first one.
      const saved = model.replay?.saved ?? model.filters
      return navigate(model, { ...emptyFilters, session_id: [msg.session.session_id] }, { session: msg.session, saved })
    }

    case 'ReplayExited':
      if (model.replay === null) return [model, []]
      return navigate(model, model.replay.saved, null)

    case 'UrlChanged':
      return [{ filters: filtersFromSearch(msg.search), replay: null }, []]

    default:
      return assertNever(msg)
  }
}
