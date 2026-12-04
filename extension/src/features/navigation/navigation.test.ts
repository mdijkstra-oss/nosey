import type { KeyEvent } from '@nosey/api'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { startNavigation } from './navigation.ts'

function setVisibility(state: DocumentVisibilityState): void {
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state })
  document.dispatchEvent(new Event('visibilitychange'))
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
    vi.useRealTimers()
    setVisibility('visible')
    history.replaceState(null, '', '/')
  })

  const start = (): void => {
    stop = startNavigation((event) => events.push(event))
  }

  it('sends a navigation without the fragment at start', () => {
    // 📦 Given a page at /start with a fragment
    history.replaceState(null, '', '/start?q=1#top')

    // ⚡ When navigation capture starts
    start()

    // ✅ Then one navigation with the URL without its fragment is sent
    expect(events).toEqual([
      { id: expect.any(String) as string, kind: 'navigation', at: expect.any(String) as string, url: `${location.origin}/start?q=1` },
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

  it('sends on popstate when the URL changed and ignores a fragment change', () => {
    // 📦 Given running capture on /a
    history.replaceState(null, '', '/a')
    start()

    // ⚡ When the fragment changes, then the path changes, and each fires its event
    history.replaceState(null, '', '/a#part')
    window.dispatchEvent(new HashChangeEvent('hashchange'))
    history.replaceState(null, '', '/b')
    window.dispatchEvent(new PopStateEvent('popstate'))

    // ✅ Then only the path change sends a navigation
    expect(paths(events)).toEqual(['/a', '/b'])
  })

  it('polls every 500 ms only while the page is visible', () => {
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
