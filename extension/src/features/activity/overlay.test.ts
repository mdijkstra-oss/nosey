import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ActivityEvent } from '../../shared/activity.ts'
import { createOverlay } from './overlay.ts'

const click: ActivityEvent = { id: 'c1', kind: 'click', at: '2026-12-03T12:00:00.000Z', url: 'https://a.example/' }

// The shadow root is closed, so the tests keep the root that attachShadow returns.
function openOverlay() {
  const attach = vi.spyOn(HTMLElement.prototype, 'attachShadow')
  const overlay = createOverlay()
  const root = attach.mock.results[0]?.value as ShadowRoot
  attach.mockRestore()
  const text = (selector: string) => root.querySelector(selector)?.textContent ?? ''
  return { overlay, last: () => text('.last'), counts: () => text('.counts') }
}

describe('createOverlay', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })
  afterEach(() => {
    vi.useRealTimers()
    document.documentElement.querySelectorAll('nosey-overlay').forEach((node) => {
      node.remove()
    })
  })

  it('adds a fixed host that never takes pointer events and hides its content', () => {
    // 📦 Given a page
    const page = document

    // ⚡ When the overlay is created and shows an event with a hostile id
    const { overlay, last } = openOverlay()
    overlay.show({ ...click, target: { tag: 'b', id: '<img src=x>' } })
    vi.advanceTimersToNextFrame()

    // ✅ Then the host sits on the root element, styled not to block, with a closed shadow root and text only
    expect(overlay.host.parentNode).toBe(page.documentElement)
    expect(overlay.host.style.position).toBe('fixed')
    expect(overlay.host.style.pointerEvents).toBe('none')
    expect(overlay.host.style.zIndex).toBe('2147483647')
    expect(overlay.host.shadowRoot).toBeNull()
    expect(page.querySelector('img')).toBeNull()
    expect(last()).toBe('click b#<img src=x>')
  })

  it('renders a burst of events once, in the next animation frame', () => {
    // 📦 Given an overlay
    const { overlay, last, counts } = openOverlay()

    // ⚡ When three clicks arrive before the next frame
    for (const id of ['c1', 'c2', 'c3']) overlay.show({ ...click, id })
    const beforeFrame = counts()
    vi.advanceTimersToNextFrame()

    // ✅ Then nothing showed before the frame, and the frame shows all three
    expect(beforeFrame).toBe('')
    expect(counts()).toContain('click 3')
    expect(last()).toBe('click https://a.example/')
  })

})
