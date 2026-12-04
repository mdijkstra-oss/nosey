import type { Problem, paths } from '@nosey/api'
import ky, { isHTTPError, isNetworkError, isTimeoutError, type Options } from 'ky'
import createClient, { createQuerySerializer } from 'openapi-fetch'
import { filtersToQuery, type FacetKey, type Filters } from './filters'

type Query<P extends keyof paths> = paths[P] extends { get: { parameters: { query?: infer Q } } } ? NonNullable<Q> : never

export type SessionsQuery = Query<'/v1/sessions'>
/** A null cursor asks for the first page. */
export type EventsQuery = Omit<Query<'/v1/events'>, FacetKey | 'cursor'> & { readonly filters: Filters; readonly cursor?: number | null }

const toSearch = createQuerySerializer()

function body<T>(result: { data?: T }): T {
  // ky throws on every status outside 2xx, so a missing body is a backend bug.
  if (result.data === undefined) throw new Error('The response has no body.')
  return result.data
}

/**
 * Calls the dashboard API on the page's own origin. Caddy forwards /v1 to the backend, and the browser adds the
 * basic auth header it got from the first 401 (architecture/WEB.md, Authentication). Paths, query parameters and
 * response types come from the backend's OpenAPI document through openapi-fetch. The backend is trusted, so
 * responses are not checked again here. ky sends each request: it retries a GET on its default retry statuses,
 * times out, and throws on an error status (architecture/WEB.md, Libraries).
 */
export function createApiClient({ baseUrl = '', ...options }: Options = {}) {
  const http = ky.create({ retry: { limit: 2 }, timeout: 10_000, ...options })
  const api = createClient<paths>({ baseUrl: String(baseUrl), fetch: (request) => http(request) })

  return {
    async sessions(query: SessionsQuery, signal?: AbortSignal) {
      return body(await api.GET('/v1/sessions', { params: { query }, signal: signal ?? null }))
    },
    async events({ filters, cursor, ...paging }: EventsQuery, signal?: AbortSignal) {
      const query = { ...filtersToQuery(filters), ...paging, ...(cursor == null ? {} : { cursor }) }
      return body(await api.GET('/v1/events', { params: { query }, signal: signal ?? null }))
    },
    async facets(filters: Filters, signal?: AbortSignal) {
      return body(await api.GET('/v1/events/facets', { params: { query: filtersToQuery(filters) }, signal: signal ?? null }))
    },
    /** EventSource takes a URL, not a request, so the stream has no ky call. */
    streamUrl(filters: Filters, after: number): string {
      const query: Query<'/v1/events/stream'> = { ...filtersToQuery(filters), after }
      return `/v1/events/stream?${toSearch(query)}`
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
