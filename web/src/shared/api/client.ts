import type { z } from 'zod'
import { filtersToParams, type Filters } from './filters'
import {
  errorBodySchema,
  eventsPageSchema,
  facetsSchema,
  sessionsPageSchema,
  type EventsPage,
  type Facets,
  type SessionsPage,
} from './schemas'

export const MAX_PAGE_SIZE = 500

export class ApiError extends Error {
  override readonly name = 'ApiError'

  readonly status: number | null
  readonly code: string

  constructor(status: number | null, code: string) {
    super(status === null ? code : `${String(status)} ${code}`)
    this.status = status
    this.code = code
  }
}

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

export interface ApiClient {
  sessions(query: SessionsQuery, signal?: AbortSignal): Promise<SessionsPage>
  events(query: EventsQuery, signal?: AbortSignal): Promise<EventsPage>
  facets(filters: Filters, signal?: AbortSignal): Promise<Facets>
  streamUrl(filters: Filters, after: string | null): string
}

type Fetch = (input: string, init: RequestInit) => Promise<Response>

function withPaging(params: URLSearchParams, cursor: string | null | undefined, limit: number | undefined): URLSearchParams {
  if (cursor) params.set('cursor', cursor)
  if (limit !== undefined) params.set('limit', String(limit))
  return params
}

function path(base: string, route: string, params: URLSearchParams): string {
  const query = params.toString()
  return `${base}${route}${query ? `?${query}` : ''}`
}

async function errorCode(response: Response): Promise<string> {
  try {
    const body = errorBodySchema.safeParse(await response.json())
    return body.success ? body.data.error : 'http_error'
  } catch {
    return 'http_error'
  }
}

/**
 * Calls the dashboard API on the page's own origin. Caddy forwards /v1 to the backend, and the browser adds the
 * basic auth header it got from the first 401 (architecture/WEB.md, Authentication).
 */
export function createApiClient(fetchFn: Fetch = (input, init) => fetch(input, init), base = ''): ApiClient {
  async function getJson<T>(url: string, schema: z.ZodType<T>, signal: AbortSignal | undefined): Promise<T> {
    let response: Response
    try {
      response = await fetchFn(url, { headers: { Accept: 'application/json' }, credentials: 'same-origin', ...(signal ? { signal } : {}) })
    } catch (error) {
      if (error instanceof DOMException && error.name === 'AbortError') throw error
      throw new ApiError(null, 'network_error')
    }
    if (!response.ok) throw new ApiError(response.status, await errorCode(response))
    const parsed = schema.safeParse(await response.json())
    if (!parsed.success) throw new ApiError(response.status, 'invalid_response')
    return parsed.data
  }

  return {
    sessions(query, signal) {
      const params = withPaging(new URLSearchParams(), query.cursor, query.limit)
      return getJson(path(base, '/v1/sessions', params), sessionsPageSchema, signal)
    },
    events(query, signal) {
      const params = withPaging(filtersToParams(query.filters), query.cursor, query.limit)
      if (query.order) params.set('order', query.order)
      return getJson(path(base, '/v1/events', params), eventsPageSchema, signal)
    },
    facets(filters, signal) {
      return getJson(path(base, '/v1/events/facets', filtersToParams(filters)), facetsSchema, signal)
    },
    streamUrl(filters, after) {
      const params = filtersToParams(filters)
      if (after) params.set('after', after)
      return path(base, '/v1/events/stream', params)
    },
  }
}

export function errorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    if (error.status === 401) return 'Not signed in. Reload the page to enter the dashboard password.'
    if (error.code === 'network_error') return 'The server cannot be reached.'
    return `Request failed (${error.message}).`
  }
  return 'Request failed.'
}
