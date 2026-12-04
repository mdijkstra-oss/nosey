import { onScopeDispose } from 'vue'

/**
 * Runs one request at a time for a slice. A new request aborts the one before it, and so does the end of the
 * component scope. An aborted request reports nothing, so a stale answer never reaches dispatch.
 */
export function latestRequest() {
  let current: AbortController | null = null
  onScopeDispose(() => current?.abort())

  return function request<T>(send: (signal: AbortSignal) => Promise<T>, onLoaded: (value: T) => void, onFailed: (error: unknown) => void): void {
    current?.abort()
    const controller = new AbortController()
    current = controller
    send(controller.signal).then(
      (value) => {
        if (!controller.signal.aborted) onLoaded(value)
      },
      (error: unknown) => {
        if (!controller.signal.aborted) onFailed(error)
      },
    )
  }
}
