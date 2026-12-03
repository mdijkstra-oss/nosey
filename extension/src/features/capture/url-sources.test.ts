import { afterEach, describe, expect, it } from 'vitest'
import { manualTimers } from '../../testing/manual-timers.ts'
import { startUrlSources } from './url-sources.ts'

function setVisibility(state: DocumentVisibilityState): void {
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state })
  document.dispatchEvent(new Event('visibilitychange'))
}

function setup() {
  const candidates: string[] = []
  const timers = manualTimers()
  const stop = startUrlSources({
    window,
    document,
    timers,
    now: () => new Date('2026-12-03T12:00:00.000Z'),
    onCandidate: (url) => candidates.push(url),
  })
  return { candidates, timers, stop }
}

describe('startUrlSources', () => {
  let stop = (): void => undefined
  afterEach(() => {
    stop()
    setVisibility('visible')
    history.replaceState(null, '', '/')
  })

  it('sends the URL at start', () => {
    // 📦 Given a page at /start
    history.replaceState(null, '', '/start')

    // ⚡ When the sources start
    const sources = setup()
    stop = sources.stop

    // ✅ Then one candidate with the current URL is sent
    expect(sources.candidates).toEqual([location.href])
  })

  it('sends on popstate and hashchange', () => {
    // 📦 Given running sources
    const sources = setup()
    stop = sources.stop

    // ⚡ When popstate and hashchange fire
    window.dispatchEvent(new PopStateEvent('popstate'))
    window.dispatchEvent(new HashChangeEvent('hashchange'))

    // ✅ Then each sends a candidate
    expect(sources.candidates).toHaveLength(3)
  })

  it('checks after a click at 0 ms and at 300 ms', () => {
    // 📦 Given running sources and a link that calls pushState
    const sources = setup()
    stop = sources.stop
    document.body.innerHTML = '<a id="go">go</a>'

    // ⚡ When the link is clicked, the app pushes a URL, and 300 ms pass
    document.getElementById('go')?.click()
    history.pushState(null, '', '/after-click')
    sources.timers.advance(300)

    // ✅ Then both follow-up checks send the new URL
    expect(sources.candidates.slice(1)).toEqual([location.href, location.href])
    expect(location.pathname).toBe('/after-click')
  })

  it('checks after a submit', () => {
    // 📦 Given running sources and a form
    const sources = setup()
    stop = sources.stop
    document.body.innerHTML = '<form></form>'

    // ⚡ When the form fires submit and the follow-up delays pass
    document.querySelector('form')?.dispatchEvent(new Event('submit', { bubbles: true }))
    sources.timers.advance(300)

    // ✅ Then two follow-up candidates are sent
    expect(sources.candidates).toHaveLength(3)
  })

  it('polls every 500 ms only while the page is visible', () => {
    // 📦 Given running sources on a visible page
    setVisibility('visible')
    const sources = setup()
    stop = sources.stop

    // ⚡ When the URL changes while visible, then while hidden, and the interval passes each time
    history.pushState(null, '', '/visible-change')
    sources.timers.advance(500)
    setVisibility('hidden')
    history.pushState(null, '', '/hidden-change')
    sources.timers.advance(1500)
    const whileHidden = sources.timers.pending()

    // ✅ Then the poll found the first change only and no timer runs while hidden
    expect(sources.candidates.map((url) => new URL(url).pathname)).toEqual(['/', '/visible-change'])
    expect(whileHidden).toBe(0)
  })
})
