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
    document.documentElement.querySelectorAll('nosey-overlay').forEach((node) => {
      node.remove()
    })
    document.body.innerHTML = ''
  })

  const start = (ignore: Node): void => {
    stop = startCapture(ignore, (event) => events.push(event))
  }

  it('ignores events from the overlay and captures events from the page', () => {
    // 📦 Given an overlay host and a page button
    const host = document.createElement('nosey-overlay')
    document.documentElement.append(host)
    document.body.innerHTML = '<button id="buy">Buy</button>'
    start(host)

    // ⚡ When both are clicked
    host.dispatchEvent(new MouseEvent('click', { bubbles: true, composed: true }))
    document.querySelector('button')?.click()

    // ✅ Then only the page click is captured
    expect(events.map((e) => e.target?.id)).toEqual(['buy'])
  })

  it('debounces input per field', () => {
    // 📦 Given two text fields
    document.body.innerHTML = '<input id="a"><input id="b">'
    start(document.createElement('div'))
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
    start(document.createElement('div'))
    document.querySelector('input')?.dispatchEvent(new Event('input', { bubbles: true }))

    // ⚡ When capture stops and the page gets a click
    stop()
    document.body.click()
    vi.advanceTimersByTime(400)

    // ✅ Then nothing is captured
    expect(events).toEqual([])
  })
})
