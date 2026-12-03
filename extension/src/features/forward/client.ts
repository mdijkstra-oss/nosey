import type { KeyEvent } from '../../shared/contract/ingest.ts'

export type SendOutcome = 'sent' | 'retry' | 'unknown-session' | 'drop'

export type BackendClientDeps = {
  readonly backendUrl: string
  readonly sessionId: () => Promise<string>
  readonly fetch: typeof globalThis.fetch
}

// 401: the session webhook can arrive after the first event (architecture/BACKEND.md, Session authentication).
// 400 and 413: the body itself is wrong, so a retry cannot succeed.
export function outcomeForStatus(status: number): SendOutcome {
  if (status >= 200 && status < 300) return 'sent'
  if (status === 401) return 'unknown-session'
  if (status === 429 || status >= 500) return 'retry'
  return 'drop'
}

export function createBackendClient(deps: BackendClientDeps): (event: KeyEvent) => Promise<SendOutcome> {
  const endpoint = new URL('/v1/events', deps.backendUrl).href
  return async (event) => {
    try {
      const response = await deps.fetch(endpoint, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-Session-Id': await deps.sessionId() },
        body: JSON.stringify(event),
        credentials: 'omit',
      })
      return outcomeForStatus(response.status)
    } catch {
      return 'retry'
    }
  }
}

/** Caches a successful result. A failure is not cached, so the next call tries again. */
export function cacheSuccess<T>(load: () => Promise<T>): () => Promise<T> {
  let cached: Promise<T> | null = null
  return () => {
    cached ??= load().catch((error: unknown) => {
      cached = null
      throw error
    })
    return cached
  }
}
