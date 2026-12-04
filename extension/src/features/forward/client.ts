import type { KeyEvent } from '../../shared/contract.ts'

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
  const endpoint = new URL('/v1/events', backendUrl).href
  let sessionId: string | undefined
  return async (event) => {
    try {
      sessionId ??= await readSessionId()
      const response = await fetch(endpoint, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-Session-Id': sessionId },
        body: JSON.stringify(event),
        credentials: 'omit',
      })
      return outcomeForStatus(response.status)
    } catch {
      return 'retry'
    }
  }
}
