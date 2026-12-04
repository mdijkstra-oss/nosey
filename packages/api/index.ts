// Names for the generated types. openapi.d.ts comes from backend/openapi.json (pnpm generate).
import type { components, operations, paths } from './openapi.d.ts'

export type { paths }

type Schemas = components['schemas']

export type Session = Schemas['dashboard.Session']
export type SessionsPage = Schemas['dashboard.SessionsPage']
export type AuditEvent = Schemas['dashboard.EventsPage']['items'][number]
export type EventKind = AuditEvent['kind']
export type EventsPage = Schemas['dashboard.EventsPage']
export type Facets = Schemas['dashboard.Facets']
export type Problem = Schemas['v2.ErrorModel']

export type KeyEvent = NonNullable<operations['post-event']['requestBody']>['content']['application/json']
export type KeyEventForm = Schemas['ingest.Form']

type StreamMessage = operations['stream-events']['responses'][200]['content']['text/event-stream'][number]
/** The data of a GET /v1/events/stream message, by SSE event name. */
export type StreamData<E extends StreamMessage['event']> = Extract<StreamMessage, { event: E }>['data']
