import { auditEventSchema, sessionSchema, type AuditEvent, type Session } from './schemas'

// SSE message names from architecture/BACKEND.md (Live updates).
export type StreamMessage =
  | { readonly type: 'audit_event'; readonly event: AuditEvent; readonly seq: number }
  | { readonly type: 'session'; readonly session: Session }

export function parseStreamMessage(type: string, data: string, lastEventId: string): StreamMessage | null {
  let json: unknown
  try {
    json = JSON.parse(data)
  } catch {
    return null
  }
  if (type === 'audit_event') {
    const parsed = auditEventSchema.safeParse(json)
    const seq = Number(lastEventId)
    return parsed.success && lastEventId !== '' && Number.isSafeInteger(seq) && seq > 0 ? { type, event: parsed.data, seq } : null
  }
  if (type === 'session') {
    const parsed = sessionSchema.safeParse(json)
    return parsed.success ? { type, session: parsed.data } : null
  }
  return null
}

export interface StreamHandlers {
  onOpen(): void
  onMessage(message: StreamMessage): void
  /** `closed` is true when the browser gave up and will not reconnect (for example after a non-200 answer). */
  onError(closed: boolean): void
}

// EventSource.CLOSED, written out so the module loads where EventSource is not defined (tests).
const EVENT_SOURCE_CLOSED = 2

export interface StreamSource {
  readonly readyState: number
  addEventListener(type: string, listener: (event: MessageEvent<string>) => void): void
  close(): void
}

export function openStream(
  url: string,
  handlers: StreamHandlers,
  create: (url: string) => StreamSource = (u) => new EventSource(u),
): () => void {
  const source = create(url)
  const onData = (event: MessageEvent<string>): void => {
    const message = parseStreamMessage(event.type, event.data, event.lastEventId)
    if (message) handlers.onMessage(message)
    else console.warn('nosey: dropped an invalid stream message', event.type)
  }
  source.addEventListener('open', () => { handlers.onOpen() })
  source.addEventListener('error', () => { handlers.onError(source.readyState === EVENT_SOURCE_CLOSED) })
  source.addEventListener('audit_event', onData)
  source.addEventListener('session', onData)
  return () => { source.close() }
}
