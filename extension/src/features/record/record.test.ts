import { afterEach, describe, expect, it, vi } from 'vitest'
import type { KeyEvent } from '@nosey/api'
import { createRecorder, type LogEntry } from './record.ts'

function navigation(n: number): KeyEvent {
  return {
    id: `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`,
    kind: 'navigation',
    at: '2026-12-04T19:00:00.000Z',
    url: `https://a.example/${String(n)}`,
  }
}

describe('recorder', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('writes each key event with the session id to the audit log and calls no backend', async () => {
    // 📦 Given a session id and a fetch that must not be called
    const fetch = vi.fn<typeof globalThis.fetch>()
    vi.stubGlobal('fetch', fetch)
    const logged: LogEntry[] = []
    const record = createRecorder((entry) => logged.push(entry), () => Promise.resolve('s-1'))

    // ⚡ When two events are recorded
    await Promise.all([record(navigation(1)), record(navigation(2))])

    // ✅ Then both are logged in order, with the session id, and fetch is not called
    expect(logged).toEqual([
      { ...navigation(1), session_id: 's-1' },
      { ...navigation(2), session_id: 's-1' },
    ])
    expect(fetch).not.toHaveBeenCalled()
  })

  it('drops an event that log() refuses, with a warning, and records the next', async () => {
    // 📦 Given a log() that throws once
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => undefined)
    const logged: string[] = []
    let calls = 0
    const log = (entry: LogEntry): void => {
      calls++
      if (calls === 1) throw new Error('audit log app is off')
      logged.push(entry.id)
    }
    const record = createRecorder(log, () => Promise.resolve('s-1'))

    // ⚡ When two events are recorded
    await record(navigation(1))
    await record(navigation(2))

    // ✅ Then only the second is logged, once, and the drop is warned
    expect(logged).toEqual([navigation(2).id])
    expect(calls).toBe(2)
    expect(warn).toHaveBeenCalledOnce()
  })

  it('reads the session id once', async () => {
    // 📦 Given a session id reader
    const readSessionId = vi.fn(() => Promise.resolve('s-1'))
    const record = createRecorder(() => undefined, readSessionId)

    // ⚡ When three events are recorded
    await Promise.all([record(navigation(1)), record(navigation(2)), record(navigation(3))])

    // ✅ Then the id is read once
    expect(readSessionId).toHaveBeenCalledOnce()
  })
})
