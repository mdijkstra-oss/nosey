import { afterEach, assert, describe, expect, it, vi } from 'vitest'
import type { KeyEvent } from '@nosey/api'
import { createBackendClient, outcomeForStatus } from './client.ts'

const event: KeyEvent = { id: '7f8c1c1e-1f0b-4a51-9d8e-2b6a8f2e9c11', kind: 'navigation', at: '2026-12-03T12:00:00.000Z', url: 'https://a.example/' }

describe('backend client', () => {
  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  it('posts the event with the session id and the send time', async () => {
    // 📦 Given a fetch that answers 201 and a clock at 12:00:05
    vi.useFakeTimers({ now: Date.parse('2026-12-03T12:00:05.000Z') })
    const fetch = vi.fn<typeof globalThis.fetch>(() => Promise.resolve(new Response(null, { status: 201 })))
    vi.stubGlobal('fetch', fetch)
    const send = createBackendClient('https://nosey-api.example', () => Promise.resolve('session-1'))

    // ⚡ When an event is sent
    const outcome = await send(event)
    const request = fetch.mock.calls[0]?.[0]

    // ✅ Then it is one POST to /v1/events with X-Session-Id, no credentials and the JSON body
    expect(outcome).toBe('sent')
    expect(fetch).toHaveBeenCalledTimes(1)
    assert(request instanceof Request)
    expect([request.method, request.url, request.credentials]).toEqual(['POST', 'https://nosey-api.example/v1/events', 'omit'])
    expect(request.headers.get('X-Session-Id')).toBe('session-1')
    expect(request.headers.get('X-Sent-At')).toBe('2026-12-03T12:00:05.000Z')
    expect(request.headers.get('Content-Type')).toBe('application/json')
    expect(await request.text()).toBe(JSON.stringify(event))
  })

  it('retries on a network error', async () => {
    // 📦 Given a fetch that fails
    vi.stubGlobal('fetch', () => Promise.reject(new TypeError('network')))
    const send = createBackendClient('https://nosey-api.example', () => Promise.resolve('s'))

    // ⚡ When an event is sent
    const outcome = await send(event)

    // ✅ Then the outcome is retry
    expect(outcome).toBe('retry')
  })

  it('retries until the session id is known, then keeps it', async () => {
    // 📦 Given a session id that fails once
    vi.stubGlobal('fetch', () => Promise.resolve(new Response(null, { status: 201 })))
    const readSessionId = vi.fn<() => Promise<string>>().mockRejectedValueOnce(new Error('not ready')).mockResolvedValue('s')
    const send = createBackendClient('https://nosey-api.example', readSessionId)

    // ⚡ When three events are sent
    const outcomes = [await send(event), await send(event), await send(event)]

    // ✅ Then the first is a retry and the id is read twice only
    expect(outcomes).toEqual(['retry', 'sent', 'sent'])
    expect(readSessionId).toHaveBeenCalledTimes(2)
  })

  it.each([
    [201, 'sent'],
    [401, 'unknown-session'],
    [429, 'retry'],
    [500, 'retry'],
    [503, 'retry'],
    [400, 'drop'],
    [422, 'drop'],
    [413, 'drop'],
  ] as const)('maps status %i to %s', (status, expected) => {
    // 📦 Given a response status
    const input = status

    // ⚡ When it is mapped
    const outcome = outcomeForStatus(input)

    // ✅ Then the outcome matches the forward rules
    expect(outcome).toBe(expected)
  })
})
