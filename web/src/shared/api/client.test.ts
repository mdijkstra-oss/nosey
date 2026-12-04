import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'
import { createApiClient, errorMessage } from './client'
import { emptyFilters } from './filters'

const eventsPage = readFileSync(join(import.meta.dirname, '../../../../packages/contract/fixtures/valid/dashboard.events_page.json'), 'utf8')

function fakeBackend(respond: () => Response) {
  const calls: string[] = []
  const api = createApiClient({
    baseUrl: 'http://dashboard.test',
    retry: 0,
    fetch: (input) => {
      calls.push(input instanceof Request ? input.url : String(input))
      return Promise.resolve(respond())
    },
  })
  return { calls, api }
}

const json = (status: number, body: string, type = 'application/json') => () =>
  new Response(body, { status, headers: { 'Content-Type': type } })

async function failure(promise: Promise<unknown>): Promise<string> {
  try {
    await promise
  } catch (error) {
    return errorMessage(error)
  }
  return 'resolved'
}

describe('api client', () => {
  it('sends filters, order, cursor and limit as query parameters', async () => {
    // 📦 Given a client on a fake backend
    const { calls, api } = fakeBackend(json(200, eventsPage))

    // ⚡ When an events page is requested
    const page = await api.events({ filters: { ...emptyFilters, session_id: ['s1'], kind: ['navigation'] }, order: 'asc', cursor: 1234, limit: 500 })

    // ✅ Then the URL holds every parameter and the page is parsed
    expect(calls).toEqual(['http://dashboard.test/v1/events?kind=navigation&session_id=s1&cursor=1234&limit=500&order=asc'])
    expect(page.items).toHaveLength(2)
  })

  it('builds the stream URL with after', () => {
    // 📦 Given a client
    const { api } = fakeBackend(json(200, '{}'))

    // ⚡ When the stream URL is built with filters, and after seq 0 without filters
    const filtered = api.streamUrl({ ...emptyFilters, host: ['a.example'] }, 42)
    const fromStart = api.streamUrl(emptyFilters, 0)

    // ✅ Then after is always present, also when it is 0
    expect(filtered).toBe('/v1/events/stream?host=a.example&after=42')
    expect(fromStart).toBe('/v1/events/stream?after=0')
  })

  it('shows the detail and the field errors of a 422 problem', async () => {
    // 📦 Given a backend that rejects a query parameter with RFC 9457 problem details
    const problem = JSON.stringify({
      title: 'Unprocessable Entity',
      status: 422,
      detail: 'validation failed',
      errors: [{ message: 'expected number <= 500', location: 'query.limit', value: 900 }],
    })
    const { api } = fakeBackend(json(422, problem, 'application/problem+json'))

    // ⚡ When events are requested
    const text = await failure(api.events({ filters: emptyFilters, limit: 900 }))

    // ✅ Then the message holds the status, the detail and the field error
    expect(text).toBe('Request failed (422 validation failed: query.limit expected number <= 500).')
  })

  it('falls back to the status when the error body is not a problem', async () => {
    // 📦 Given a proxy that answers 502 with HTML
    const { api } = fakeBackend(json(502, '<html>bad gateway</html>', 'text/html'))

    // ⚡ When sessions are requested
    const text = await failure(api.sessions({}))

    // ✅ Then the message holds the status only
    expect(text).toBe('Request failed (502).')
  })

  it('gives a sign-in hint for 401', async () => {
    // 📦 Given a backend that refuses the credentials
    const { api } = fakeBackend(json(401, '{"title":"Unauthorized","status":401}', 'application/problem+json'))

    // ⚡ When sessions are requested
    const text = await failure(api.sessions({}))

    // ✅ Then the text tells the user to reload
    expect(text).toMatch(/Reload the page/)
  })

  it('rejects a response that does not match the schema', async () => {
    // 📦 Given a backend that sends an extra field
    const { api } = fakeBackend(json(200, '{"items":[],"next_cursor":null,"extra":1}'))

    // ⚡ When sessions are requested
    const text = await failure(api.sessions({}))

    // ✅ Then the promise rejects as an answer the dashboard does not understand
    expect(text).toMatch(/does not understand/)
  })
})
