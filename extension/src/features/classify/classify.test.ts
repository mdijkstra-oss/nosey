import { assert, describe, expect, it } from 'vitest'
import type { ActivityEvent } from '../../shared/activity.ts'
import { classify } from './classify.ts'

const submit: ActivityEvent = {
  id: '0c7b0a8e-5d3e-4c47-8f0a-6b0a3d9f1e22',
  kind: 'submit',
  at: '2026-12-03T12:00:05.120Z',
  url: 'https://shop.example.com/checkout',
  target: { tag: 'form', id: 'checkout' },
  form: { id: 'checkout', name: 'checkout', action: 'https://shop.example.com/pay', method: 'post', fieldCount: 7 },
}

describe('classify', () => {
  it('turns a submit into a valid form_submitted key event', () => {
    // 📦 Given a submit activity
    const activity = submit

    // ⚡ When it is classified
    const keyEvent = classify(activity)

    // ✅ Then it is the wire shape
    expect(keyEvent).toEqual({
      id: submit.id,
      kind: 'form_submitted',
      at: submit.at,
      url: submit.url,
      form: { id: 'checkout', name: 'checkout', action: 'https://shop.example.com/pay', method: 'post', field_count: 7 },
    })
  })

  it.each(['click', 'input', 'change', 'focus', 'navigation'] as const)('ignores %s', (kind) => {
    // 📦 Given a non-submit activity
    const activity: ActivityEvent = { ...submit, kind }

    // ⚡ When it is classified
    const keyEvent = classify(activity)

    // ✅ Then nothing goes to the backend
    expect(keyEvent).toBeNull()
  })

  it('fits page values into the wire limits', () => {
    // 📦 Given a form with a script action, a long id and too many fields
    const activity: ActivityEvent = {
      ...submit,
      form: { id: 'x'.repeat(300), action: 'javascript:void(0)', method: 'post', fieldCount: 900 },
    }

    // ⚡ When it is classified
    const keyEvent = classify(activity)

    // ✅ Then the action is left out, the id is cut and the count is capped
    assert(keyEvent?.kind === 'form_submitted')
    expect(keyEvent.form).toEqual({ id: 'x'.repeat(256), method: 'post', field_count: 500 })
  })

  it.each([
    ['', 'get'],
    ['put', 'get'],
    ['get', 'get'],
    ['post', 'post'],
    ['dialog', 'dialog'],
  ])('sends method %j as %s', (method, expected) => {
    // 📦 Given a submit whose form has this method
    const activity: ActivityEvent = { ...submit, form: { method, fieldCount: 1 } }

    // ⚡ When it is classified
    const keyEvent = classify(activity)

    // ✅ Then the event has the method that the browser uses
    assert(keyEvent?.kind === 'form_submitted')
    expect(keyEvent.form.method).toBe(expected)
  })

  it('sends the page and the action without query, fragment or ids', () => {
    // 📦 Given a submit on a page and to an action that both hold an id and a query value
    const activity: ActivityEvent = {
      ...submit,
      url: 'https://shop.example.com/order/42?token=abc#pay',
      form: { action: 'https://shop.example.com/pay/9f2c41aa?card=4111', method: 'post', fieldCount: 2 },
    }

    // ⚡ When it is classified
    const keyEvent = classify(activity)

    // ✅ Then only the origin and the path pattern of each leave the page
    assert(keyEvent?.kind === 'form_submitted')
    expect(keyEvent.url).toBe('https://shop.example.com/order/:id')
    expect(keyEvent.form.action).toBe('https://shop.example.com/pay/:id')
  })

  it('cuts a page address and an action that are over 2048 characters', () => {
    // 📦 Given a submit whose page path and action path are both too long
    const long = 'x'.repeat(3000)
    const activity: ActivityEvent = {
      ...submit,
      url: `https://shop.example.com/${long}`,
      form: { action: `https://shop.example.com/pay/${long}`, method: 'post', fieldCount: 1 },
    }

    // ⚡ When it is classified
    const keyEvent = classify(activity)

    // ✅ Then both fit the backend limit, so the event is not lost
    assert(keyEvent?.kind === 'form_submitted')
    expect(keyEvent.url).toHaveLength(2048)
    expect(keyEvent.form.action).toHaveLength(2048)
  })

  it('drops a submit the backend would reject', () => {
    // 📦 Given a submit on a page that is not http or https
    const activity: ActivityEvent = { ...submit, url: 'file:///tmp/form.html' }

    // ⚡ When it is classified
    const keyEvent = classify(activity)

    // ✅ Then no key event is made
    expect(keyEvent).toBeNull()
  })
})
