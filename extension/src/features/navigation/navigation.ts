import type { KeyEvent } from '@nosey/api'
import { redactUrl, withoutFragment } from '../../shared/url.ts'

const POLL_INTERVAL_MS = 500

/**
 * Sends a `navigation` key event when the page URL, without its fragment, changes. The event holds the redacted
 * address only; the full URL stays in the page, for the compare. The first check
 * runs at start, so every page load sends one navigation, also a reload of the same URL
 * (architecture/EXTENSION.md, Navigation). Returns a function that stops all checks.
 */
export function startNavigation(onNavigation: (event: KeyEvent) => void): () => void {
  const controller = new AbortController()
  const { signal } = controller
  let lastUrl: string | undefined
  let poll: ReturnType<typeof setInterval> | undefined

  const check = (): void => {
    const current = withoutFragment(location.href)
    if (current === lastUrl) return
    lastUrl = current
    const url = redactUrl(current)
    if (url !== null) onNavigation({ id: crypto.randomUUID(), kind: 'navigation', at: new Date().toISOString(), url })
  }
  // history.pushState and replaceState fire no event, so only the poll finds them. A hidden page
  // gets no user input, so the poll stops there.
  const pollWhileVisible = (): void => {
    if (document.visibilityState === 'visible') {
      poll ??= setInterval(check, POLL_INTERVAL_MS)
    } else {
      clearInterval(poll)
      poll = undefined
    }
  }

  check()
  window.addEventListener('popstate', check, { signal })
  document.addEventListener('visibilitychange', pollWhileVisible, { signal })
  pollWhileVisible()

  return () => {
    controller.abort()
    clearInterval(poll)
  }
}
