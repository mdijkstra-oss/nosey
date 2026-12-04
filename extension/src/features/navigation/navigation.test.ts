import type { KeyEvent } from '@nosey/api'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { startNavigation } from './navigation.ts'

function setVisibility(state: DocumentVisibilityState): void {
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state })
  document.dispatchEvent(new Event('visibilitychange'))
}

// happy-dom has no Navigation API. This stands in for it: a route change fires currententrychange.
function withNavigationApi(): { route(path: string): void } {
  const navigation = new EventTarget()
  Object.defineProperty(window, 'navigation', { configurable: true, value: navigation })
  return {
    route(path) {
      history.pushState(null, '', path)
      navigation.dispatchEvent(new Event('currententrychange'))
    },
  }
}

const paths = (events: readonly KeyEvent[]): string[] => events.map((event) => new URL(event.url).pathname)

describe('startNavigation', () => {
  let stop = (): void => undefined
  let events: KeyEvent[]
  beforeEach(() => {
    vi.useFakeTimers()
    events = []
  })
  afterEach(() => {
    stop()
    Reflect.deleteProperty(window, 'navigation')
    vi.useRealTimers()
    setVisibility('visible')
    history.replaceState(null, '', '/')
  })

  const start = (): void => {
    stop = startNavigation((event) => events.push(event))
  }

  it('sends a navigation with the redacted address at start', () => {
    // 📦 Given a page at /start/42 with a query and a fragment
    history.replaceState(null, '', '/start/42?q=1#top')

    // ⚡ When navigation capture starts
    start()

    // ✅ Then one navigation is sent, with the origin and the path pattern only
    expect(events).toEqual([
      { id: expect.any(String) as string, kind: 'navigation', at: expect.any(String) as string, url: `${location.origin}/start/:id` },
    ])
  })

  it('sends a navigation again when the same URL loads again', () => {
    // 📦 Given a page that sent its navigation
    history.replaceState(null, '', '/cart')
    start()

    // ⚡ When the page reloads, which starts a new content script
    stop()
    start()

    // ✅ Then each page load sends one navigation
    expect(paths(events)).toEqual(['/cart', '/cart'])
  })

  it('sends a navigation when only the query or an id changes, with the same address', () => {
    // 📦 Given running capture on /user/1
    history.replaceState(null, '', '/user/1')
    start()

    // ⚡ When the id changes, then the query, and each fires popstate
    history.replaceState(null, '', '/user/2')
    window.dispatchEvent(new PopStateEvent('popstate'))
    history.replaceState(null, '', '/user/2?tab=orders')
    window.dispatchEvent(new PopStateEvent('popstate'))

    // ✅ Then each page change sends a navigation, and no id or query leaves the page
    expect(paths(events)).toEqual(['/user/:id', '/user/:id', '/user/:id'])
    expect(events.map((event) => new URL(event.url).search)).toEqual(['', '', ''])
  })

  it('sends on popstate when the URL changed and ignores a fragment change', () => {
    // 📦 Given running capture on /a
    history.replaceState(null, '', '/a')
    start()

    // ⚡ When the fragment changes, then the path changes, and each fires popstate
    history.replaceState(null, '', '/a#part')
    window.dispatchEvent(new PopStateEvent('popstate'))
    history.replaceState(null, '', '/b')
    window.dispatchEvent(new PopStateEvent('popstate'))

    // ✅ Then only the path change sends a navigation
    expect(paths(events)).toEqual(['/a', '/b'])
  })

  it('sends one navigation for each of two fast route changes when the browser has the Navigation API', () => {
    // 📦 Given running capture in a browser with the Navigation API
    const api = withNavigationApi()
    history.replaceState(null, '', '/')
    start()

    // ⚡ When the app changes the route twice in one task, then only the fragment
    api.route('/a')
    api.route('/b')
    api.route('/b#part')
    const timers = vi.getTimerCount()

    // ✅ Then each route change sent its navigation at once, and no poll runs
    expect(paths(events)).toEqual(['/', '/a', '/b'])
    expect(timers).toBe(0)
  })

  it.each([
    [true, ['/cart', '/cart']],
    [false, ['/cart']],
  ])('sends a navigation on pageshow only when the page came from the back/forward cache (persisted %s)', (persisted, expected) => {
    // 📦 Given a page that sent its navigation
    history.replaceState(null, '', '/cart')
    start()

    // ⚡ When the page is shown again
    // happy-dom's PageTransitionEvent does not take persisted from its init.
    window.dispatchEvent(Object.assign(new Event('pageshow'), { persisted }))

    // ✅ Then only a restored page sends a new navigation for the same URL
    expect(paths(events)).toEqual(expected)
  })

  it('polls every 500 ms only while the page is visible, in a browser without the Navigation API', () => {
    // 📦 Given running capture on a visible page
    setVisibility('visible')
    start()

    // ⚡ When the URL changes while visible, then while hidden, and the interval passes each time
    history.pushState(null, '', '/visible-change')
    vi.advanceTimersByTime(500)
    setVisibility('hidden')
    history.pushState(null, '', '/hidden-change')
    vi.advanceTimersByTime(1500)
    const whileHidden = vi.getTimerCount()

    // ✅ Then the poll found the first change only and no timer runs while hidden
    expect(paths(events)).toEqual(['/', '/visible-change'])
    expect(whileHidden).toBe(0)
  })
})
