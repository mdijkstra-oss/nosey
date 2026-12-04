import { describe, expect, it } from 'vitest'
import { withoutFragment } from './url.ts'

describe('withoutFragment', () => {
  it.each([
    ['https://a.example/p?q=1#top', 'https://a.example/p?q=1'],
    ['https://a.example/p', 'https://a.example/p'],
    ['https://a.example/#', 'https://a.example/'],
  ])('turns %s into %s', (input, expected) => {
    // 📦 Given a URL
    const url = input

    // ⚡ When the fragment is removed
    const result = withoutFragment(url)

    // ✅ Then only the part before the first # remains
    expect(result).toBe(expected)
  })
})
