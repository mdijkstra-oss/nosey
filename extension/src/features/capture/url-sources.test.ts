import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { startUrlSources } from './url-sources.ts'

function setVisibility(state: DocumentVisibilityState): void {
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state })
  document.dispatchEvent(new Event('visibilitychange'))
}

describe('startUrlSources', () => {
  let stop = (): void => undefined
  let candidates: string[]
  beforeEach(() => {
    vi.useFakeTimers()
    candidates = []
  })
  afterEach(() => {
    stop()
    vi.useRealTimers()
    setVisibility('visible')
    history.replaceState(null, '', '/')
  })

  const start = (): void => {
    stop = startUrlSources((url) => candidates.push(url))
  }

  it('sends the URL at start', () => {
    // 📦 Given a page at /start
    history.replaceState(null, '', '/start')

    // ⚡ When the sources start
    start()

    // ✅ Then one candidate with the current URL is sent
    expect(candidates).toEqual([location.href])
  })

  it('sends on popstate and hashchange', () => {
    // 📦 Given running sources
    start()

    // ⚡ When popstate and hashchange fire
    window.dispatchEvent(new PopStateEvent('popstate'))
    window.dispatchEvent(new HashChangeEvent('hashchange'))

    // ✅ Then each sends a candidate
    expect(candidates).toHaveLength(3)
  })

  it('checks after a click at 0 ms and at 300 ms', () => {
    // 📦 Given running sources and a link that calls pushState
    start()
    document.body.innerHTML = '<a id="go">go</a>'

    // ⚡ When the link is clicked, the app pushes a URL, and 300 ms pass
    document.getElementById('go')?.click()
    history.pushState(null, '', '/after-click')
    vi.advanceTimersByTime(300)

    // ✅ Then both follow-up checks send the new URL
    expect(candidates.slice(1)).toEqual([location.href, location.href])
    expect(location.pathname).toBe('/after-click')
  })

  it('checks after a submit', () => {
    // 📦 Given running sources and a form
    start()
    document.body.innerHTML = '<form></form>'

    // ⚡ When the form fires submit and the follow-up delays pass
    document.querySelector('form')?.dispatchEvent(new Event('submit', { bubbles: true }))
    vi.advanceTimersByTime(300)

    // ✅ Then two follow-up candidates are sent
    expect(candidates).toHaveLength(3)
  })

  it('polls every 500 ms only while the page is visible', () => {
    // 📦 Given running sources on a visible page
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
    expect(candidates.map((url) => new URL(url).pathname)).toEqual(['/', '/visible-change'])
    expect(whileHidden).toBe(0)
  })
})
