import { afterEach, describe, expect, it } from 'vitest'
import type { ActivityEvent } from '../../shared/activity/activity-event.ts'
import { manualTimers } from '../../testing/manual-timers.ts'
import { startCapture } from './capture.ts'

function setup(ignore: Node) {
  const events: ActivityEvent[] = []
  const timers = manualTimers()
  let next = 0
  const stop = startCapture({
    document,
    ignore,
    timers,
    now: () => new Date(Date.UTC(2026, 11, 3, 12, 0, 0, next)),
    newId: () => `id-${String(++next)}`,
    onActivity: (event) => events.push(event),
  })
  return { events, timers, stop }
}

describe('startCapture', () => {
  let stop = (): void => undefined
  afterEach(() => {
    stop()
    document.documentElement.querySelectorAll('nosey-overlay').forEach((node) => {
      node.remove()
    })
    document.body.innerHTML = ''
  })

  it('ignores events from the overlay and captures events from the page', () => {
    // 📦 Given an overlay host and a page button
    const host = document.createElement('nosey-overlay')
    document.documentElement.append(host)
    document.body.innerHTML = '<button id="buy">Buy</button>'
    const capture = setup(host)
    stop = capture.stop

    // ⚡ When both are clicked
    host.dispatchEvent(new MouseEvent('click', { bubbles: true, composed: true }))
    document.querySelector('button')?.click()

    // ✅ Then only the page click is captured
    expect(capture.events.map((e) => e.target?.id)).toEqual(['buy'])
  })

  it('debounces input per field', () => {
    // 📦 Given two text fields
    document.body.innerHTML = '<input id="a"><input id="b">'
    const capture = setup(document.createElement('div'))
    stop = capture.stop
    const [a, b] = Array.from(document.querySelectorAll('input'))

    // ⚡ When a gets three inputs and b one, then the debounce time passes
    for (const field of [a, a, b, a]) field?.dispatchEvent(new Event('input', { bubbles: true }))
    capture.timers.advance(400)

    // ✅ Then one input event per field is captured
    expect(capture.events.map((e) => [e.kind, e.target?.id])).toEqual([
      ['input', 'b'],
      ['input', 'a'],
    ])
  })
})
