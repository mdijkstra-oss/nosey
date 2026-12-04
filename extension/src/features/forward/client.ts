import type { KeyEvent, paths } from '@nosey/api'
import createClient from 'openapi-fetch'

export type Outcome = 'sent' | 'retry' | 'unknown-session' | 'drop'

// 401: the session webhook can arrive after the first event (architecture/BACKEND.md, Session authentication).
// Any other 4xx (for example 422 or 413): the body is wrong, so a retry cannot succeed.
export function outcomeForStatus(status: number): Outcome {
  if (status >= 200 && status < 300) return 'sent'
  if (status === 401) return 'unknown-session'
  if (status === 429 || status >= 500) return 'retry'
  return 'drop'
}

/** Posts one key event. A network error or a missing session id is a retry. The session id is kept after the first success. */
export function createBackendClient(backendUrl: string, readSessionId: () => Promise<string>): (event: KeyEvent) => Promise<Outcome> {
  // fetch is read on each call, not once here, so a test can replace it.
  const api = createClient<paths>({ baseUrl: new URL(backendUrl).origin, fetch: (request) => globalThis.fetch(request) })
  let sessionId: string | undefined
  return async (event) => {
    try {
      sessionId ??= await readSessionId()
      const { response } = await api.POST('/v1/events', {
        // The backend uses only X-Sent-At minus at, so a wrong clock and time in the queue do not move the event (architecture/BACKEND.md, Event time).
        params: { header: { 'X-Session-Id': sessionId, 'X-Sent-At': new Date().toISOString() } },
        body: event,
        credentials: 'omit',
        // Only the status matters, so the body is not read.
        parseAs: 'stream',
      })
      return outcomeForStatus(response.status)
    } catch {
      return 'retry'
    }
  }
}
