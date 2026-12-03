import { describe, expect, it } from 'vitest'
import { backgroundBrowser } from './browser.ts'

type Api = Parameters<typeof backgroundBrowser>[0]

function fakeApi(sessionInfo: unknown): Api {
  return {
    runtime: { sendMessage: () => Promise.resolve(undefined), onMessage: { addListener: () => undefined } },
    tabs: { onUpdated: { addListener: () => undefined } },
    storage: { session: { get: () => Promise.resolve({}), set: () => Promise.resolve() } },
    webfuseSession: { getSessionInfo: () => Promise.resolve(sessionInfo), env: { backendUrl: 'https://b.example', n: 1 } },
  }
}

describe('backgroundBrowser', () => {
  it('reads the session id and string env values', async () => {
    // 📦 Given a Webfuse API with session info
    const browser = backgroundBrowser(fakeApi({ sessionId: 'abc', space: {} }))

    // ⚡ When the session id and env values are read
    const sessionId = await browser.getSessionId()
    const env = [browser.env('backendUrl'), browser.env('n'), browser.env('missing')]

    // ✅ Then the id and the string value are returned, others are undefined
    expect(sessionId).toBe('abc')
    expect(env).toEqual(['https://b.example', undefined, undefined])
  })

  it('fails when the session info has no session id', async () => {
    // 📦 Given session info without sessionId
    const browser = backgroundBrowser(fakeApi({}))

    // ⚡ When the session id is read
    const result = browser.getSessionId()

    // ✅ Then it rejects
    await expect(result).rejects.toThrow('no sessionId')
  })
})
