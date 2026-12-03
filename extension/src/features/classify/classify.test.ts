import { describe, expect, it } from 'vitest'
import type { ActivityEvent } from '../../shared/activity/activity-event.ts'
import { keyEventSchema } from '../../shared/contract/ingest.ts'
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

    // ✅ Then it is the wire shape and passes the contract schema
    expect(keyEvent).toEqual({
      id: submit.id,
      kind: 'form_submitted',
      at: submit.at,
      url: submit.url,
      form: { id: 'checkout', name: 'checkout', action: 'https://shop.example.com/pay', method: 'post', field_count: 7 },
    })
    expect(keyEventSchema.safeParse(keyEvent).success).toBe(true)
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
    expect(keyEvent?.form).toEqual({ id: 'x'.repeat(256), method: 'post', field_count: 500 })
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
