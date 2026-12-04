import type { AuditEvent, EventsPage, Session } from '@nosey/api'

type NavigationEvent = Extract<AuditEvent, { kind: 'navigation' }>

let counter = 0

function uuid(n: number): string {
  return `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`
}

export function makeEvent(occurredAt: string, overrides: Partial<Omit<NavigationEvent, 'kind'>> = {}): NavigationEvent {
  counter += 1
  return {
    id: uuid(counter),
    seq: counter,
    session_id: 'session-a',
    kind: 'navigation',
    occurred_at: occurredAt,
    received_at: occurredAt,
    at: occurredAt,
    url: 'https://shop.example.com/cart',
    host: 'shop.example.com',
    path: '/cart',
    path_pattern: '/cart',
    is_sensitive: false,
    ...overrides,
  }
}

export function makeSession(overrides: Partial<Session> = {}): Session {
  return {
    session_id: 'session-a',
    space_id: '4933',
    started_at: '2026-12-03T12:00:00.000Z',
    ended_at: '2026-12-03T12:10:00.000Z',
    status: 'ended',
    ...overrides,
  }
}

export function makePage(items: readonly AuditEvent[], nextCursor: number | null = null, headCursor = 100): EventsPage {
  return { items: [...items], head_cursor: headCursor, next_cursor: nextCursor }
}
