import { describe, expect, it } from 'vitest'
import { readEnv, readSessionId, type WebfuseApi } from './browser.ts'

function fakeApi(sessionInfo: unknown): WebfuseApi {
  return {
    runtime: { sendMessage: () => Promise.resolve(undefined), onMessage: { addListener: () => undefined } },
    tabs: { onUpdated: { addListener: () => undefined } },
    storage: { session: { get: () => Promise.resolve({}), set: () => Promise.resolve() } },
    webfuseSession: { getSessionInfo: () => Promise.resolve(sessionInfo), env: { backendUrl: 'https://b.example', n: 1 } },
  }
}

describe('Webfuse API', () => {
  it('reads the session id and string env values', async () => {
    // 📦 Given a Webfuse API with session info
    const api = fakeApi({ sessionId: 'abc', space: {} })

    // ⚡ When the session id and env values are read
    const sessionId = await readSessionId(api)
    const env = [readEnv(api, 'backendUrl'), readEnv(api, 'n'), readEnv(api, 'missing')]

    // ✅ Then the id and the string value are returned, others are undefined
    expect(sessionId).toBe('abc')
    expect(env).toEqual(['https://b.example', undefined, undefined])
  })

  it('fails when the session info has no session id', async () => {
    // 📦 Given session info without sessionId
    const api = fakeApi({})

    // ⚡ When the session id is read
    const result = readSessionId(api)

    // ✅ Then it rejects
    await expect(result).rejects.toThrow('no sessionId')
  })
})
