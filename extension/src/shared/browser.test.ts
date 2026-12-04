import { describe, expect, it } from 'vitest'
import { readSessionId, type WebfuseApi } from './browser.ts'

function fakeApi(sessionInfo: unknown): WebfuseApi {
  return {
    runtime: { sendMessage: () => Promise.resolve(undefined), onMessage: { addListener: () => undefined } },
    webfuseSession: { getSessionInfo: () => Promise.resolve(sessionInfo), log: () => undefined },
  }
}

describe('Webfuse API', () => {
  it('reads the session id', async () => {
    // 📦 Given a Webfuse API with session info
    const api = fakeApi({ sessionId: 'abc', space: {} })

    // ⚡ When the session id is read
    const sessionId = await readSessionId(api)

    // ✅ Then the id is returned
    expect(sessionId).toBe('abc')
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
