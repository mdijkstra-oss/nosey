import { describe, expect, it } from 'vitest'
import { detect, emptyDetector, type DetectorState, type UrlCandidate } from './detector.ts'

const at = '2026-12-03T12:00:00.000Z'

function run(candidates: readonly UrlCandidate[], state: DetectorState = emptyDetector) {
  let n = 0
  const newId = () => `00000000-0000-4000-8000-${String(++n).padStart(12, '0')}`
  const emitted = []
  for (const candidate of candidates) {
    const [next, navigation] = detect(state, candidate, newId)
    state = next
    if (navigation !== null) emitted.push(navigation)
  }
  return { state, emitted }
}

describe('URL change detector', () => {
  it('emits a navigation for a pushState change reported by a candidate', () => {
    // 📦 Given a tab that loaded /home
    const { state } = run([{ tabKey: '1', url: 'https://shop.example.com/home', at }])

    // ⚡ When the interval source reports the URL after pushState
    const { emitted } = run([{ tabKey: '1', url: 'https://shop.example.com/checkout?step=2', at }], state)

    // ✅ Then one navigation with that URL and time is emitted
    expect(emitted).toEqual([
      { id: '00000000-0000-4000-8000-000000000001', kind: 'navigation', at, url: 'https://shop.example.com/checkout?step=2' },
    ])
  })

  it('counts a URL reported by two sources once', () => {
    // 📦 Given the same new URL from popstate and from tabs.onUpdated
    const candidates = [
      { tabKey: '1', url: 'https://shop.example.com/cart', at },
      { tabKey: '1', url: 'https://shop.example.com/cart', at: '2026-12-03T12:00:00.300Z' },
    ]

    // ⚡ When both reach the detector
    const { emitted } = run(candidates)

    // ✅ Then one navigation is emitted, with the time of the first candidate
    expect(emitted.map((e) => e.at)).toEqual([at])
  })

  it('ignores a change of the fragment only', () => {
    // 📦 Given a tab on /docs
    const { state } = run([{ tabKey: '1', url: 'https://a.example/docs', at }])

    // ⚡ When the fragment changes twice
    const { emitted } = run(
      [
        { tabKey: '1', url: 'https://a.example/docs#intro', at },
        { tabKey: '1', url: 'https://a.example/docs#usage', at },
      ],
      state,
    )

    // ✅ Then no navigation is emitted
    expect(emitted).toEqual([])
  })

  it('keeps one last URL per tab key', () => {
    // 📦 Given two tabs on the same URL
    const url = 'https://a.example/'

    // ⚡ When each tab reports it, and tab 1 reports it again
    const { emitted } = run([
      { tabKey: '1', url, at },
      { tabKey: '2', url, at },
      { tabKey: '1', url, at },
    ])

    // ✅ Then each tab gets its own first navigation and the repeat is dropped
    expect(emitted).toHaveLength(2)
  })

  it('remembers but does not emit a URL the backend would reject', () => {
    // 📦 Given an about:blank page
    const candidates = [
      { tabKey: '1', url: 'about:blank', at },
      { tabKey: '1', url: 'about:blank', at },
    ]

    // ⚡ When it is reported
    const { emitted, state } = run(candidates)

    // ✅ Then nothing is emitted
    expect(emitted).toEqual([])
    expect(state.get('1')).toBe('about:blank')
  })
})
