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
  // Without the Navigation API, history.pushState and replaceState fire no event, so only the poll finds them.
  // A hidden page gets no user input, so the poll stops there.
  const pollWhileVisible = (): void => {
    if (document.visibilityState === 'visible') {
      poll ??= setInterval(check, POLL_INTERVAL_MS)
    } else {
      clearInterval(poll)
      poll = undefined
    }
  }

  check()
  // The DOM types say the Navigation API is always there. Firefox before 147 and Safari before 26.2 do not have it
  // (https://caniuse.com/mdn-api_navigation).
  const navigation = (window as Partial<Pick<Window, 'navigation'>>).navigation
  if (navigation !== undefined) {
    // Fires after each same-document change of the URL, also for pushState and replaceState, when location holds
    // the new URL. The navigate event fires before that, and a page can still cancel it.
    navigation.addEventListener('currententrychange', check, { signal })
  } else {
    window.addEventListener('popstate', check, { signal })
    document.addEventListener('visibilitychange', pollWhileVisible, { signal })
    pollWhileVisible()
  }
  // A page from the back/forward cache runs no script again and keeps its last URL, so nothing above sees it
  // (https://web.dev/articles/bfcache).
  window.addEventListener(
    'pageshow',
    (event) => {
      if (!event.persisted) return
      lastUrl = undefined
      check()
    },
    { signal },
  )

  return () => {
    controller.abort()
    clearInterval(poll)
  }
}
