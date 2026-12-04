import { emptyFilters, filtersFromParams, filtersToParams, type Filters } from '../shared/api/filters'

const REPLAY_PARAM = 'replay'

export function filtersFromSearch(search: string): Filters {
  return search === '' || search === '?' ? emptyFilters : filtersFromParams(new URLSearchParams(search))
}

/** The id of the session that the URL asks to replay. */
export function replayFromSearch(search: string): string | null {
  return new URLSearchParams(search).get(REPLAY_PARAM) || null
}

/** The query part of the page URL, with the leading `?`, or `''` without filters and without a replay. */
export function searchFromFilters(filters: Filters, replay: string | null = null): string {
  const params = filtersToParams(filters)
  if (replay !== null) params.set(REPLAY_PARAM, replay)
  const query = params.toString()
  return query === '' ? '' : `?${query}`
}
