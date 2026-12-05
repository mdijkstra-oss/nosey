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

  // dispatchEvent gives isTrusted false. The test sets it, because only a browser makes a trusted event.
  const userDoes = (target: Element | null | undefined, type: string): void => {
    const event = new Event(type, { bubbles: true })
    Object.defineProperty(event, 'isTrusted', { value: true })
    target?.dispatchEvent(event)
  }

  const start = (): void => {
    stop = startCapture((event) => events.push(event))
  }

  it('captures a click on the page', () => {
    // 📦 Given a page button
    document.body.innerHTML = '<button id="buy">Buy</button>'
    start()

    // ⚡ When it is clicked
    userDoes(document.querySelector('button'), 'click')

    // ✅ Then the click is captured with its target
    expect(events.map((e) => e.target?.id)).toEqual(['buy'])
  })

  it('ignores an event that a page script made', () => {
    // 📦 Given a page with a form and a button
    document.body.innerHTML = '<form id="pay"><button id="buy">Buy</button></form>'
    start()

    // ⚡ When a script clicks the button and dispatches a submit
    document.querySelector('button')?.dispatchEvent(new Event('click', { bubbles: true }))
    document.querySelector('form')?.dispatchEvent(new Event('submit', { bubbles: true }))

    // ✅ Then nothing is captured
    expect(events).toEqual([])
  })

  it('debounces input per field', () => {
    // 📦 Given two text fields
    document.body.innerHTML = '<input id="a"><input id="b">'
    start()
    const [a, b] = Array.from(document.querySelectorAll('input'))

    // ⚡ When a gets three inputs and b one, then the debounce time passes
    for (const field of [a, a, b, a]) userDoes(field, 'input')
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
    userDoes(document.querySelector('input'), 'input')

    // ⚡ When capture stops and the user clicks
    stop()
    userDoes(document.body, 'click')
    vi.advanceTimersByTime(400)

    // ✅ Then nothing is captured
    expect(events).toEqual([])
  })
})
