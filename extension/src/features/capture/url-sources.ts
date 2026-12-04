const POLL_INTERVAL_MS = 500
const FOLLOW_UP_DELAYS_MS = [0, 300]

// Sources only report the current URL. The background detector decides if it changed
// (architecture/EXTENSION.md, URL change detector). Returns a function that stops all sources.
export function startUrlSources(onCandidate: (url: string, at: string) => void): () => void {
  const controller = new AbortController()
  const { signal } = controller
  let lastSent = ''
  let poll: ReturnType<typeof setInterval> | undefined

  const send = (): void => {
    lastSent = location.href
    onCandidate(lastSent, new Date().toISOString())
  }
  // The poll is there for pushState, which fires no event. It reports a URL only when it differs
  // from the last one sent, so an idle page sends no messages.
  const check = (): void => {
    if (location.href !== lastSent) send()
  }
  const afterInteraction = (): void => {
    for (const delay of FOLLOW_UP_DELAYS_MS) setTimeout(send, delay)
  }
  const pollWhileVisible = (): void => {
    if (document.visibilityState === 'visible') {
      poll ??= setInterval(check, POLL_INTERVAL_MS)
    } else {
      clearInterval(poll)
      poll = undefined
    }
  }

  send()
  window.addEventListener('popstate', send, { signal })
  window.addEventListener('hashchange', send, { signal })
  document.addEventListener('click', afterInteraction, { capture: true, passive: true, signal })
  document.addEventListener('submit', afterInteraction, { capture: true, passive: true, signal })
  document.addEventListener('visibilitychange', pollWhileVisible, { signal })
  pollWhileVisible()

  return () => {
    controller.abort()
    clearInterval(poll)
  }
}
