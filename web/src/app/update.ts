import { emptyFilters, toggleFilter, type Filters } from '../shared/api/filters'
import { assertNever } from '../shared/elm/types'
import type { AppModel } from './model'
import type { AppEffect, AppMsg } from './msg'
import { filtersFromSearch, replayFromSearch, searchFromFilters } from './url'

type Result = readonly [AppModel, readonly AppEffect[]]

const searchOf = (model: AppModel): string => searchFromFilters(model.filters, model.replay?.session.session_id ?? null)

/** The view that a URL asks for. The URL holds only the id of a replay, so its session loads first. */
function fromUrl(search: string, current: AppModel | null): Result {
  const filters = filtersFromSearch(search)
  const sessionId = replayFromSearch(search)
  if (sessionId === null) return [{ filters, replay: null, pendingReplay: null }, []]
  if (current?.replay?.session.session_id === sessionId) return [current, []]
  return [{ filters, replay: null, pendingReplay: sessionId }, [{ type: 'FetchReplaySession', sessionId }]]
}

export function init(search: string): Result {
  return fromUrl(search, null)
}

/** Moves to a new view: the filters and the replay. A new view gets a history entry, an equal one does not. */
function navigate(model: AppModel, filters: Filters, replay: AppModel['replay']): Result {
  const next: AppModel = { filters, replay, pendingReplay: null }
  const search = searchOf(next)
  return search === searchOf(model) ? [next, []] : [next, [{ type: 'PushUrl', search }]]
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

    case 'ReplaySessionLoaded': {
      if (model.pendingReplay !== msg.sessionId) return [model, []]
      if (msg.session === null || msg.session.status === 'live') return [{ ...model, pendingReplay: null }, []]
      // The URL already names this replay, so it gets no new history entry. A link has no view from before the
      // replay, so the exit goes to the full log.
      return [
        { filters: { ...emptyFilters, session_id: [msg.sessionId] }, replay: { session: msg.session, saved: emptyFilters }, pendingReplay: null },
        [],
      ]
    }

    case 'UrlChanged':
      return fromUrl(msg.search, model)

    default:
      return assertNever(msg)
  }
}
