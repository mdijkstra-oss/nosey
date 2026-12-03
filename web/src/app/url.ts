import { emptyFilters, filtersFromParams, filtersToParams, type Filters } from '../shared/api/filters'

export function filtersFromSearch(search: string): Filters {
  return search === '' || search === '?' ? emptyFilters : filtersFromParams(new URLSearchParams(search))
}

/** The query part of the page URL, with the leading `?`, or `''` without filters. */
export function searchFromFilters(filters: Filters): string {
  const query = filtersToParams(filters).toString()
  return query === '' ? '' : `?${query}`
}
