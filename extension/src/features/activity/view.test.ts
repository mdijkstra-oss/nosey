import { describe, expect, it } from 'vitest'
import type { ActivityEvent } from '../../shared/activity.ts'
import { add, emptyState } from './tally.ts'
import { createView } from './view.ts'

const click: ActivityEvent = { id: 'c1', kind: 'click', at: '2026-12-03T12:00:00.000Z', url: 'https://a.example/' }

describe('createView', () => {
  it('shows the counts and the last event as text only', () => {
    // 📦 Given a view, and a state with two clicks, the last one on an element with a hostile id
    const root = document.createElement('div')
    const view = createView(root)
    const state = add(add(emptyState(), click), { ...click, id: 'c2', target: { tag: 'b', id: '<img src=x>' } })

    // ⚡ When the state is shown
    view.show(state)

    // ✅ Then the count and the last event are text, and no element came from the id
    expect(root.querySelector('img')).toBeNull()
    expect(root.querySelector('.last')?.textContent).toBe('click b#<img src=x>')
    expect([...root.querySelectorAll('dt')].map((node) => node.textContent)).toContain('click')
    expect(root.querySelector('dd')?.textContent).toBe('2')
  })

  it('shows a waiting text before the first event', () => {
    // 📦 Given a new view
    const root = document.createElement('div')
    const view = createView(root)

    // ⚡ When the empty state is shown
    view.show(emptyState())

    // ✅ Then the waiting text stays and each count is 0
    expect(root.querySelector('.last')?.textContent).toBe('waiting for activity')
    expect([...root.querySelectorAll('dd')].every((node) => node.textContent === '0')).toBe(true)
  })
})
