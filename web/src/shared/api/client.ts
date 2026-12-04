import type { EventsPage, Facets, Problem, SessionsPage } from '@nosey/api'
import ky, { isHTTPError, isNetworkError, isTimeoutError, type Options } from 'ky'
import { filtersToParams, type Filters } from './filters'

export interface EventsQuery {
  readonly filters: Filters
  readonly order?: 'asc' | 'desc'
  readonly cursor?: number | null
  readonly limit?: number
}

export interface SessionsQuery {
  readonly cursor?: number | null
  readonly limit?: number
}

function withPaging(params: URLSearchParams, cursor: number | null | undefined, limit: number | undefined): URLSearchParams {
  if (cursor != null) params.set('cursor', String(cursor))
  if (limit !== undefined) params.set('limit', String(limit))
  return params
}

/**
 * Calls the dashboard API on the page's own origin. Caddy forwards /v1 to the backend, and the browser adds the
 * basic auth header it got from the first 401 (architecture/WEB.md, Authentication). The response types come from
 * the backend's OpenAPI document. The backend is trusted, so responses are not checked again here. A GET is retried
 * on ky's default retry statuses (architecture/WEB.md, Libraries).
 */
export function createApiClient(options: Options = {}) {
  const http = ky.create({ retry: { limit: 2 }, timeout: 10_000, ...options })

  return {
    sessions(query: SessionsQuery, signal?: AbortSignal) {
      return http.get('/v1/sessions', { searchParams: withPaging(new URLSearchParams(), query.cursor, query.limit), signal }).json<SessionsPage>()
    },
    events(query: EventsQuery, signal?: AbortSignal) {
      const params = withPaging(filtersToParams(query.filters), query.cursor, query.limit)
      if (query.order) params.set('order', query.order)
      return http.get('/v1/events', { searchParams: params, signal }).json<EventsPage>()
    },
    facets(filters: Filters, signal?: AbortSignal) {
      return http.get('/v1/events/facets', { searchParams: filtersToParams(filters), signal }).json<Facets>()
    },
    /** EventSource takes a URL, not a request, so the stream has no ky call. */
    streamUrl(filters: Filters, after: number): string {
      const params = filtersToParams(filters)
      params.set('after', String(after))
      return `/v1/events/stream?${params.toString()}`
    },
  }
}

export type ApiClient = ReturnType<typeof createApiClient>

// Loose on purpose: an error body may come from a proxy, and a bad body must not hide the HTTP status.
function isProblem(data: unknown): data is Problem {
  return typeof data === 'object' && data !== null && !Array.isArray(data)
}

function problemText(problem: Problem): string | null {
  const fields = (problem.errors ?? []).map((e) => [e.location, e.message].filter(Boolean).join(' ')).filter(Boolean)
  const head = problem.detail ?? problem.title ?? null
  return [head, ...fields].filter((part) => part !== null).join(': ') || null
}

export function errorMessage(error: unknown): string {
  if (isHTTPError(error)) {
    const status = error.response.status
    if (status === 401) return 'Not signed in. Reload the page to enter the dashboard password.'
    const text = isProblem(error.data) ? problemText(error.data) : null
    return text === null ? `Request failed (${status}).` : `Request failed (${status} ${text}).`
  }
  if (isNetworkError(error)) return 'The server cannot be reached.'
  if (isTimeoutError(error)) return 'The server did not answer in time.'
  return 'Request failed.'
}
