import { describe, expect, it } from 'vitest'
import { openStream, parseStreamMessage, type StreamMessage, type StreamSource } from './stream'
import { makeEvent, makeSession } from '../../testing/builders'

class FakeSource implements StreamSource {
  readyState = 0
  closed = false
  readonly listeners = new Map<string, ((event: MessageEvent<string>) => void)[]>()

  addEventListener(type: string, listener: (event: MessageEvent<string>) => void): void {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), listener])
  }

  close(): void {
    this.closed = true
  }

  emit(type: string, data = '', lastEventId = ''): void {
    for (const listener of this.listeners.get(type) ?? []) listener(new MessageEvent(type, { data, lastEventId }))
  }
}

describe('stream messages', () => {
  it('parses an audit_event with its seq', () => {
    // 📦 Given an event as the backend sends it
    const event = makeEvent('2026-12-03T12:00:00.000Z')

    // ⚡ When the message is parsed
    const message = parseStreamMessage('audit_event', JSON.stringify(event), '1234')

    // ✅ Then it carries the event and the seq from the id line
    expect(message).toEqual({ type: 'audit_event', event, seq: 1234 })
  })

  it.each([
    ['session', 'not json', ''],
    ['audit_event', 'not json', '1'],
    ['audit_event', JSON.stringify(makeEvent('2026-12-03T12:00:00.000Z')), ''],
    ['audit_event', JSON.stringify(makeEvent('2026-12-03T12:00:00.000Z')), 'c2VxOjQy'],
    ['unknown', '{}', ''],
  ])('drops an invalid %s message (%s, id %s)', (type, data, lastEventId) => {
    // 📦 Given a message that is not JSON, has no seq, or has an unknown name
    const id = lastEventId

    // ⚡ When it is parsed
    const message = parseStreamMessage(type, data, id)

    // ✅ Then nothing comes out
    expect(message).toBeNull()
  })

  it('forwards messages, open and error, and closes the source', () => {
    // 📦 Given a stream on a fake source
    const source = new FakeSource()
    const received: (StreamMessage | string)[] = []
    const close = openStream('/v1/events/stream', {
      onOpen: () => received.push('open'),
      onError: (closed) => received.push(closed ? 'closed' : 'retrying'),
      onMessage: (message) => received.push(message),
    }, () => source)
    const session = makeSession()

    // ⚡ When the source opens, sends a session, fails for good, and the stream is closed
    source.emit('open')
    source.emit('session', JSON.stringify(session))
    source.readyState = 2
    source.emit('error')
    close()

    // ✅ Then each step reached the handlers in order
    expect(received).toEqual(['open', { type: 'session', session }, 'closed'])
    expect(source.closed).toBe(true)
  })
})
