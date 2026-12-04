import ky, { isHTTPError, isNetworkError, isTimeoutError, SchemaValidationError, type Options } from 'ky'
import { filtersToParams, type Filters } from './filters'
import { eventsPageSchema, facetsSchema, problemSchema, sessionsPageSchema, type Problem } from './schemas'

export interface EventsQuery {
  readonly filters: Filters
  readonly order?: 'asc' | 'desc'
  readonly cursor?: string | null
  readonly limit?: number
}

export interface SessionsQuery {
  readonly cursor?: string | null
  readonly limit?: number
}

function withPaging(params: URLSearchParams, cursor: string | null | undefined, limit: number | undefined): URLSearchParams {
  if (cursor) params.set('cursor', cursor)
  if (limit !== undefined) params.set('limit', String(limit))
  return params
}

/**
 * Calls the dashboard API on the page's own origin. Caddy forwards /v1 to the backend, and the browser adds the
 * basic auth header it got from the first 401 (architecture/WEB.md, Authentication). Responses are checked against
 * the Zod schemas; a failed check rejects with ky's SchemaValidationError. A GET is retried on ky's default retry
 * statuses (architecture/WEB.md, Libraries).
 */
export function createApiClient(options: Options = {}) {
  const http = ky.create({ retry: { limit: 2 }, timeout: 10_000, ...options })

  return {
    sessions(query: SessionsQuery, signal?: AbortSignal) {
      return http.get('/v1/sessions', { searchParams: withPaging(new URLSearchParams(), query.cursor, query.limit), signal }).json(sessionsPageSchema)
    },
    events(query: EventsQuery, signal?: AbortSignal) {
      const params = withPaging(filtersToParams(query.filters), query.cursor, query.limit)
      if (query.order) params.set('order', query.order)
      return http.get('/v1/events', { searchParams: params, signal }).json(eventsPageSchema)
    },
    facets(filters: Filters, signal?: AbortSignal) {
      return http.get('/v1/events/facets', { searchParams: filtersToParams(filters), signal }).json(facetsSchema)
    },
    /** EventSource takes a URL, not a request, so the stream has no ky call. */
    streamUrl(filters: Filters, after: string | null): string {
      const params = filtersToParams(filters)
      if (after) params.set('after', after)
      const query = params.toString()
      return query === '' ? '/v1/events/stream' : `/v1/events/stream?${query}`
    },
  }
}

export type ApiClient = ReturnType<typeof createApiClient>

function problemText(problem: Problem): string | null {
  const fields = (problem.errors ?? []).map((e) => [e.location, e.message].filter(Boolean).join(' ')).filter(Boolean)
  const head = problem.detail ?? problem.title ?? null
  return [head, ...fields].filter((part) => part !== null).join(': ') || null
}

export function errorMessage(error: unknown): string {
  if (isHTTPError(error)) {
    const status = error.response.status
    if (status === 401) return 'Not signed in. Reload the page to enter the dashboard password.'
    const problem = problemSchema.safeParse(error.data)
    const text = problem.success ? problemText(problem.data) : null
    return text === null ? `Request failed (${status}).` : `Request failed (${status} ${text}).`
  }
  if (isNetworkError(error)) return 'The server cannot be reached.'
  if (isTimeoutError(error)) return 'The server did not answer in time.'
  if (error instanceof SchemaValidationError) return 'The server sent an answer the dashboard does not understand.'
  return 'Request failed.'
}
