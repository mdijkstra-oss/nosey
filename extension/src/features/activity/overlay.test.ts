import { afterEach, describe, expect, it } from 'vitest'
import { initialModel } from './model.ts'
import { createOverlay } from './overlay.ts'

describe('createOverlay', () => {
  afterEach(() => {
    document.documentElement.querySelectorAll('nosey-overlay').forEach((node) => {
      node.remove()
    })
  })

  it('adds a fixed host that never takes pointer events and hides its content', () => {
    // 📦 Given a page
    const page = document

    // ⚡ When the overlay is created and renders a model with a hostile id
    const overlay = createOverlay(page)
    overlay.render({
      ...initialModel,
      last: { id: 'x', kind: 'click', at: '2026-12-03T12:00:00.000Z', url: 'https://a.example/', target: { tag: 'b', id: '<img src=x>' } },
    })

    // ✅ Then the host sits on the root element, styled not to block, with a closed shadow root
    expect(overlay.host.parentNode).toBe(page.documentElement)
    expect(overlay.host.style.position).toBe('fixed')
    expect(overlay.host.style.pointerEvents).toBe('none')
    expect(overlay.host.style.zIndex).toBe('2147483647')
    expect(overlay.host.shadowRoot).toBeNull()
    expect(page.querySelector('img')).toBeNull()
  })
})
