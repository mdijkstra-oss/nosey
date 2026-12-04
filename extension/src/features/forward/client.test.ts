import { afterEach, describe, expect, it, vi } from 'vitest'
import type { KeyEvent } from '../../shared/contract.ts'
import { createBackendClient, outcomeForStatus } from './client.ts'

const event: KeyEvent = { id: '7f8c1c1e-1f0b-4a51-9d8e-2b6a8f2e9c11', kind: 'navigation', at: '2026-12-03T12:00:00.000Z', url: 'https://a.example/' }

describe('backend client', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('posts the event with the session id', async () => {
    // 📦 Given a fetch that answers 201
    const fetch = vi.fn<typeof globalThis.fetch>(() => Promise.resolve(new Response(null, { status: 201 })))
    vi.stubGlobal('fetch', fetch)
    const send = createBackendClient('https://nosey-api.example', () => Promise.resolve('session-1'))

    // ⚡ When an event is sent
    const outcome = await send(event)

    // ✅ Then it is a POST to /v1/events with X-Session-Id and the JSON body
    expect(outcome).toBe('sent')
    expect(fetch.mock.calls).toEqual([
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
