import type { KeyEvent } from '@nosey/api'
import { isHttpUrl, withoutFragment } from '../../shared/url.ts'

const POLL_INTERVAL_MS = 500

/**
 * Sends a `navigation` key event when the page URL, without its fragment, changes. The first check
 * runs at start, so every page load sends one navigation, also a reload of the same URL
 * (architecture/EXTENSION.md, Navigation). Returns a function that stops all checks.
 */
export function startNavigation(onNavigation: (event: KeyEvent) => void): () => void {
  const controller = new AbortController()
  const { signal } = controller
  let lastUrl: string | undefined
  let poll: ReturnType<typeof setInterval> | undefined

  const check = (): void => {
    const url = withoutFragment(location.href)
    if (url === lastUrl) return
    lastUrl = url
    if (isHttpUrl(url)) onNavigation({ id: crypto.randomUUID(), kind: 'navigation', at: new Date().toISOString(), url })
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
  window.addEventListener('hashchange', check, { signal })
  document.addEventListener('visibilitychange', pollWhileVisible, { signal })
  pollWhileVisible()

  return () => {
    controller.abort()
    clearInterval(poll)
  }
}
