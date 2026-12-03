import type { Timers, TimerId } from '../../shared/timers/timers.ts'

export type UrlSourceDeps = {
  readonly window: Pick<Window, 'addEventListener' | 'removeEventListener' | 'location'>
  readonly document: Pick<Document, 'addEventListener' | 'removeEventListener' | 'visibilityState'>
  readonly timers: Timers
  readonly now: () => Date
  readonly onCandidate: (url: string, at: string) => void
  readonly intervalMs?: number
  readonly followUpDelaysMs?: readonly number[]
}

// Sources only report the current URL. The background detector decides if it changed
// (architecture/EXTENSION.md, URL change detector).
export function startUrlSources(deps: UrlSourceDeps): () => void {
  const intervalMs = deps.intervalMs ?? 500
  const followUpDelaysMs = deps.followUpDelaysMs ?? [0, 300]
  const options: AddEventListenerOptions = { capture: true, passive: true }
  const followUps = new Set<TimerId>()
  let lastSent = ''
  let interval: TimerId | null = null

  const send = (): void => {
    lastSent = deps.window.location.href
    deps.onCandidate(lastSent, deps.now().toISOString())
  }
  // The poll exists for pushState, which fires no event. Sending an unchanged URL twice a second
  // would only add message traffic, so the poll reports a URL only when it differs from the last one sent.
  const poll = (): void => {
    if (deps.window.location.href !== lastSent) send()
  }
  const afterInteraction = (): void => {
    for (const delay of followUpDelaysMs) {
      const id = deps.timers.setTimeout(() => {
        followUps.delete(id)
        send()
      }, delay)
      followUps.add(id)
    }
  }
  const syncInterval = (): void => {
    const visible = deps.document.visibilityState === 'visible'
    if (visible && interval === null) interval = deps.timers.setInterval(poll, intervalMs)
    if (!visible && interval !== null) {
      deps.timers.clearInterval(interval)
      interval = null
    }
  }

  send()
  deps.window.addEventListener('popstate', send)
  deps.window.addEventListener('hashchange', send)
  deps.document.addEventListener('click', afterInteraction, options)
  deps.document.addEventListener('submit', afterInteraction, options)
  deps.document.addEventListener('visibilitychange', syncInterval)
  syncInterval()

  return () => {
    deps.window.removeEventListener('popstate', send)
    deps.window.removeEventListener('hashchange', send)
    deps.document.removeEventListener('click', afterInteraction, options)
    deps.document.removeEventListener('submit', afterInteraction, options)
    deps.document.removeEventListener('visibilitychange', syncInterval)
    if (interval !== null) deps.timers.clearInterval(interval)
    for (const id of followUps) deps.timers.clearTimeout(id)
  }
}
