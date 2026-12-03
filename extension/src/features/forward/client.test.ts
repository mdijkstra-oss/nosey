import { describe, expect, it } from 'vitest'
import type { KeyEvent } from '../../shared/contract/ingest.ts'
import { backoffDelay } from './backoff.ts'
import { cacheSuccess, createBackendClient, outcomeForStatus } from './client.ts'

const event: KeyEvent = { id: '7f8c1c1e-1f0b-4a51-9d8e-2b6a8f2e9c11', kind: 'navigation', at: '2026-12-03T12:00:00.000Z', url: 'https://a.example/' }

describe('backend client', () => {
  it('posts the event with the session id', async () => {
    // 📦 Given a fetch that records its call
    const calls: [RequestInfo | URL, RequestInit | undefined][] = []
    const send = createBackendClient({
      backendUrl: 'https://nosey-api.example',
      sessionId: () => Promise.resolve('session-1'),
      fetch: (input, init) => {
        calls.push([input, init])
        return Promise.resolve(new Response(null, { status: 201 }))
      },
    })

    // ⚡ When an event is sent
    const outcome = await send(event)

    // ✅ Then it is a POST to /v1/events with X-Session-Id and the JSON body
    expect(outcome).toBe('sent')
    expect(calls).toEqual([
      [
        'https://nosey-api.example/v1/events',
        {
          method: 'POST',
          headers: { 'Content-Type': 'application/json', 'X-Session-Id': 'session-1' },
          body: JSON.stringify(event),
          credentials: 'omit',
        },
      ],
    ])
  })

  it('retries on a network error', async () => {
    // 📦 Given a fetch that fails
    const send = createBackendClient({
      backendUrl: 'https://nosey-api.example',
      sessionId: () => Promise.resolve('s'),
      fetch: () => Promise.reject(new TypeError('network')),
    })

    // ⚡ When an event is sent
    const outcome = await send(event)

    // ✅ Then the outcome is retry
    expect(outcome).toBe('retry')
  })

  it.each([
    [201, 'sent'],
    [401, 'unknown-session'],
    [429, 'retry'],
    [500, 'retry'],
    [503, 'retry'],
    [400, 'drop'],
    [413, 'drop'],
  ] as const)('maps status %i to %s', (status, expected) => {
    // 📦 Given a response status
    const input = status

    // ⚡ When it is mapped
    const outcome = outcomeForStatus(input)

    // ✅ Then the outcome matches the forward rules
    expect(outcome).toBe(expected)
  })

  it('backs off from 1 s, doubling, to at most 30 s', () => {
    // 📦 Given the first seven attempts
    const attempts = [0, 1, 2, 3, 4, 5, 6]

    // ⚡ When their delays are computed
    const delays = attempts.map(backoffDelay)

    // ✅ Then they double and stop at 30 s
    expect(delays).toEqual([1000, 2000, 4000, 8000, 16000, 30000, 30000])
  })

  it('caches the session id after success only', async () => {
    // 📦 Given a loader that fails once
    let calls = 0
    const load = cacheSuccess(() => (++calls === 1 ? Promise.reject(new Error('not ready')) : Promise.resolve('s')))

    // ⚡ When it is called three times
    const first = await load().catch(() => 'failed')
    const second = await load()
    const third = await load()

    // ✅ Then the failure was retried and the success was cached
    expect([first, second, third]).toEqual(['failed', 's', 's'])
    expect(calls).toBe(2)
  })
})
