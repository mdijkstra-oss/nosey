import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'
import { ApiError, createApiClient, errorMessage } from './client'
import { emptyFilters } from './filters'

const eventsPage = readFileSync(join(import.meta.dirname, '../../../../packages/contract/fixtures/valid/dashboard.events_page.json'), 'utf8')

function fakeFetch(status: number, body: string) {
  const calls: string[] = []
  const fetchFn = (input: string): Promise<Response> => {
    calls.push(input)
    return Promise.resolve(new Response(body, { status, headers: { 'Content-Type': 'application/json' } }))
  }
  return { calls, fetchFn }
}

describe('api client', () => {
  it('sends filters, order, cursor and limit as query parameters', async () => {
    // 📦 Given a client on a fake fetch
    const { calls, fetchFn } = fakeFetch(200, eventsPage)
    const api = createApiClient(fetchFn)

    // ⚡ When an events page is requested
    const page = await api.events({ filters: { ...emptyFilters, session_id: ['s1'], kind: ['navigation'] }, order: 'asc', cursor: 'c1', limit: 500 })

    // ✅ Then the URL holds every parameter and the page is parsed
    expect(calls).toEqual(['/v1/events?kind=navigation&session_id=s1&cursor=c1&limit=500&order=asc'])
    expect(page.items).toHaveLength(2)
  })

  it('builds the stream URL with after', () => {
    // 📦 Given a client
    const api = createApiClient(fakeFetch(200, '{}').fetchFn)

    // ⚡ When the stream URL is built with and without a cursor
    const withCursor = api.streamUrl({ ...emptyFilters, host: ['a.example'] }, 'abc')
    const withoutCursor = api.streamUrl(emptyFilters, null)

    // ✅ Then after is present only with a cursor
    expect(withCursor).toBe('/v1/events/stream?host=a.example&after=abc')
    expect(withoutCursor).toBe('/v1/events/stream')
  })

  it('turns an error body into an ApiError with its code', async () => {
    // 📦 Given a backend that refuses the credentials
    const api = createApiClient(fakeFetch(401, '{"error":"unauthorized"}').fetchFn)

    // ⚡ When sessions are requested
    const result = api.sessions({})

    // ✅ Then the promise rejects with the status and code
    await expect(result).rejects.toEqual(new ApiError(401, 'unauthorized'))
  })

  it('rejects a response that does not match the schema', async () => {
    // 📦 Given a backend that sends an extra field
    const api = createApiClient(fakeFetch(200, '{"items":[],"next_cursor":null,"extra":1}').fetchFn)

    // ⚡ When sessions are requested
    const result = api.sessions({})

    // ✅ Then the promise rejects as an invalid response
    await expect(result).rejects.toMatchObject({ code: 'invalid_response' })
  })

  it('gives a sign-in hint for 401', () => {
    // 📦 Given a 401 error
    const error = new ApiError(401, 'unauthorized')

    // ⚡ When it is turned into text
    const text = errorMessage(error)

    // ✅ Then the text tells the user to reload
    expect(text).toMatch(/Reload the page/)
  })
})
