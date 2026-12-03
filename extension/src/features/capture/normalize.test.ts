import { beforeEach, describe, expect, it } from 'vitest'
import { normalize } from './normalize.ts'

const base = { id: 'id-1', at: '2026-12-03T12:00:00.000Z', url: 'https://shop.example.com/checkout' }

describe('normalize', () => {
  beforeEach(() => {
    document.body.innerHTML = ''
  })

  it('turns a click on a button into a click event with the target', () => {
    // 📦 Given a labelled button
    document.body.innerHTML = '<button id="buy" name="buy" type="submit" aria-label="Buy now">Buy</button>'
    const button = document.querySelector('button')

    // ⚡ When the click is normalized
    const event = normalize({ ...base, type: 'click', target: button })

    // ✅ Then the event names the button
    expect(event).toEqual({
      ...base,
      kind: 'click',
      target: { tag: 'button', id: 'buy', name: 'buy', type: 'submit', label: 'Buy now' },
    })
  })

  it('maps focusin to focus and reads the label element', () => {
    // 📦 Given an input with a label
    document.body.innerHTML = '<label for="email">  E-mail\n address </label><input id="email" type="email">'
    const input = document.querySelector('input')

    // ⚡ When the focus is normalized
    const event = normalize({ ...base, type: 'focusin', target: input })

    // ✅ Then the kind is focus and the label text is collapsed
    expect(event?.kind).toBe('focus')
    expect(event?.target).toEqual({ tag: 'input', id: 'email', type: 'email', label: 'E-mail address' })
  })

  it('never reads the value of a field', () => {
    // 📦 Given an input that holds a secret value
    document.body.innerHTML = '<input name="password" type="password">'
    const input = document.querySelector('input')
    if (input) input.value = 'hunter2-secret'

    // ⚡ When input and change are normalized
    const events = ['input', 'change'].map((type) => normalize({ ...base, type, target: input }))

    // ✅ Then no event holds the value
    expect(JSON.stringify(events)).not.toContain('hunter2-secret')
    expect(events.map((e) => e?.kind)).toEqual(['input', 'change'])
  })

  it('describes a submitted form even when fields shadow its properties', () => {
    // 📦 Given a form whose fields are named like form properties (DOM clobbering)
    document.body.innerHTML = `
      <form id="checkout" name="checkout" action="/pay" method="POST">
        <input name="action" value="x"><input name="getAttribute"><select name="method"></select>
        <textarea name="id"></textarea><button>Pay</button>
      </form>`
    const form = document.querySelector('form')

    // ⚡ When the submit is normalized
    const event = normalize({ ...base, type: 'submit', target: form })

    // ✅ Then the form facts come from the attributes, not the fields
    expect(event?.form).toEqual({
      id: 'checkout',
      name: 'checkout',
      action: 'https://shop.example.com/pay',
      method: 'post',
      fieldCount: 4,
    })
  })

  it('uses the formaction and formmethod of the submitter', () => {
    // 📦 Given a submit button that overrides the form target
    document.body.innerHTML = '<form action="/a"><button formaction="/b" formmethod="dialog">Go</button></form>'
    const form = document.querySelector('form')
    const button = document.querySelector('button')

    // ⚡ When the submit is normalized with its submitter
    const event = normalize({ ...base, type: 'submit', target: form, submitter: button })

    // ✅ Then the submitter values win
    expect(event?.form).toEqual({ action: 'https://shop.example.com/b', method: 'dialog', fieldCount: 0 })
  })

  it('ignores unknown event types and targets that are not elements', () => {
    // 📦 Given a text node and an unknown type
    const text = document.createTextNode('hi')

    // ⚡ When both are normalized
    const results = [normalize({ ...base, type: 'click', target: text }), normalize({ ...base, type: 'scroll', target: document.body })]

    // ✅ Then neither gives an event
    expect(results).toEqual([null, null])
  })
})
