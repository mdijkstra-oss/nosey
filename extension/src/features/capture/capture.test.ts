import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ActivityEvent } from '../../shared/activity.ts'
import { startCapture } from './capture.ts'

describe('startCapture', () => {
  let stop = (): void => undefined
  let events: ActivityEvent[]
  beforeEach(() => {
    vi.useFakeTimers()
    events = []
  })
  afterEach(() => {
    stop()
    vi.useRealTimers()
    document.body.innerHTML = ''
  })

  const start = (): void => {
    stop = startCapture((event) => events.push(event))
  }

  it('captures a click on the page', () => {
    // 📦 Given a page button
    document.body.innerHTML = '<button id="buy">Buy</button>'
    start()

    // ⚡ When it is clicked
    document.querySelector('button')?.click()

    // ✅ Then the click is captured with its target
    expect(events.map((e) => e.target?.id)).toEqual(['buy'])
  })

  it('debounces input per field', () => {
    // 📦 Given two text fields
    document.body.innerHTML = '<input id="a"><input id="b">'
    start()
    const [a, b] = Array.from(document.querySelectorAll('input'))

    // ⚡ When a gets three inputs and b one, then the debounce time passes
    for (const field of [a, a, b, a]) field?.dispatchEvent(new Event('input', { bubbles: true }))
    vi.advanceTimersByTime(400)

    // ✅ Then one input event per field is captured
    expect(events.map((e) => [e.kind, e.target?.id])).toEqual([
      ['input', 'b'],
      ['input', 'a'],
    ])
  })

  it('stops when asked', () => {
    // 📦 Given capture on a page with a field that has a pending input
    document.body.innerHTML = '<input id="a">'
    start()
    document.querySelector('input')?.dispatchEvent(new Event('input', { bubbles: true }))

    // ⚡ When capture stops and the page gets a click
    stop()
    document.body.click()
    vi.advanceTimersByTime(400)

    // ✅ Then nothing is captured
    expect(events).toEqual([])
  })
})
