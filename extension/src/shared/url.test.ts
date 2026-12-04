import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'
import { MAX_URL_LENGTH, redactUrl, withoutFragment } from './url.ts'

// The Go test TestRedact reads the same file, so the two rules cannot drift.
const cases = JSON.parse(readFileSync(join(import.meta.dirname, '../../../packages/api/url-cases.json'), 'utf8')) as {
  in: string
  out: string
}[]

describe('redactUrl', () => {
  it.each(cases)('turns $in into $out', (c) => {
    // 📦 Given an address from the shared cases
    const url = c.in

    // ⚡ When it is redacted
    const result = redactUrl(url)

    // ✅ Then only the origin and the path remain, with :id for each id-like segment
    expect(result).toBe(c.out)
  })

  it.each([
    ['plain characters', 'x', MAX_URL_LENGTH],
    ['percent escapes', '%C3%A9', MAX_URL_LENGTH - 2],
  ])('cuts an address of %s to the length the backend takes', (_, unit, expected) => {
    // 📦 Given an address whose path alone is over the limit
    const url = `https://a.example/${unit.repeat(MAX_URL_LENGTH)}?q=1`

    // ⚡ When it is redacted
    const result = redactUrl(url)

    // ✅ Then it is cut to the limit, and no half percent escape is left at the end
    expect(result).toHaveLength(expected)
    expect(result).toMatch(/^https:\/\/a\.example\/(x+|(%C3%A9)*(%C3)?)$/)
  })

  it.each(['file:///tmp/form.html', 'javascript:void(0)', 'about:blank', 'not a url'])('gives null for %s', (input) => {
    // 📦 Given an address that is not http or https
    const url = input

    // ⚡ When it is redacted
    const result = redactUrl(url)

    // ✅ Then there is no address to send
    expect(result).toBeNull()
  })
})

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
