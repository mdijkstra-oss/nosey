import { describe, expect, it } from 'vitest'
import { formatClock, formatCount, formatDuration, formatElapsed } from './format'

describe('format', () => {
  it('formats a time as a log clock with milliseconds', () => {
    // 📦 Given a local time with milliseconds
    const iso = new Date(2026, 11, 3, 9, 1, 3, 210).toISOString()

    // ⚡ When it is formatted
    const text = formatClock(iso)

    // ✅ Then it reads hours, minutes, seconds and milliseconds
    expect(text).toBe('09:01:03.210')
  })

  it('formats a count with digit groups', () => {
    // 📦 Given a count over one thousand
    const value = 1234567

    // ⚡ When it is formatted
    const text = formatCount(value)

    // ✅ Then it has comma groups
    expect(text).toBe('1,234,567')
  })

  it.each([
    [42_000, '42s'],
    [185_000, '3m 5s'],
    [3_900_000, '1h 5m'],
    [-1, '0s'],
  ])('formats a session length of %i ms as %s', (ms, text) => {
    // 📦 Given a length
    const input = ms

    // ⚡ When it is formatted
    const result = formatDuration(input)

    // ✅ Then it shows the largest units
    expect(result).toBe(text)
  })

  it.each([
    [0, '00:00.000'],
    [61_234, '01:01.234'],
    [3_723_004, '1:02:03.004'],
    [-5, '00:00.000'],
  ])('formats a track position of %i ms as %s', (ms, text) => {
    // 📦 Given a position
    const input = ms

    // ⚡ When it is formatted
    const result = formatElapsed(input)

    // ✅ Then it reads as a clock
    expect(result).toBe(text)
  })
})
