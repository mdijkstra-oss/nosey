import { z } from 'zod'

// Zod's JIT probes for eval with new Function, which the Content-Security-Policy in web/Caddyfile blocks and
// reports. This runs before any schema below is built, because Zod reads the setting at construction.
z.config({ jitless: true })

// Shapes from architecture/BACKEND.md (Log queries, Live updates). A wire change starts in packages/contract/fixtures.

const MAX_URL_LENGTH = 2048
const MAX_FORM_TEXT_LENGTH = 256

const timestamp = z.iso.datetime()
const httpUrl = z.url({ protocol: /^https?$/ }).max(MAX_URL_LENGTH)
/** The seq of a row (architecture/BACKEND.md, Common parameters). */
const seq = z.int().nonnegative()

export const eventKindSchema = z.enum(['navigation', 'form_submitted'])
export type EventKind = z.infer<typeof eventKindSchema>

export const sessionSchema = z.strictObject({
  session_id: z.string().min(1),
  space_id: z.string().min(1),
  started_at: timestamp,
  ended_at: timestamp.nullable(),
  status: z.enum(['live', 'ended']),
})
export type Session = z.infer<typeof sessionSchema>

export const sessionsPageSchema = z.strictObject({
  items: z.array(sessionSchema),
  next_cursor: seq.nullable(),
})
export type SessionsPage = z.infer<typeof sessionsPageSchema>

const formSchema = z.strictObject({
  id: z.string().max(MAX_FORM_TEXT_LENGTH).optional(),
  name: z.string().max(MAX_FORM_TEXT_LENGTH).optional(),
  action: httpUrl.optional(),
  method: z.enum(['get', 'post', 'dialog']),
  field_count: z.int().min(0).max(500),
})
export type SubmittedForm = z.infer<typeof formSchema>

const eventFields = {
  id: z.uuid(),
  session_id: z.string().min(1),
  occurred_at: timestamp,
  received_at: timestamp,
  url: httpUrl,
  host: z.string().min(1),
  path: z.string().min(1),
  path_pattern: z.string().min(1),
  is_sensitive: z.boolean(),
}

export const auditEventSchema = z.discriminatedUnion('kind', [
  z.strictObject({ ...eventFields, kind: z.literal('navigation') }),
  z.strictObject({ ...eventFields, kind: z.literal('form_submitted'), form: formSchema }),
])
export type AuditEvent = z.infer<typeof auditEventSchema>

export const eventsPageSchema = z.strictObject({
  items: z.array(auditEventSchema),
  head_cursor: seq,
  next_cursor: seq.nullable(),
})
export type EventsPage = z.infer<typeof eventsPageSchema>

function bucket<T extends z.ZodType>(value: T) {
  return z.array(z.strictObject({ value, count: z.int().nonnegative() }))
}

export const facetsSchema = z.strictObject({
  kind: bucket(eventKindSchema),
  host: bucket(z.string()),
  path_pattern: bucket(z.string()),
  is_sensitive: bucket(z.boolean()),
  session_id: bucket(z.string()),
})
export type Facets = z.infer<typeof facetsSchema>

// RFC 9457 problem details, as Huma writes them. Loose on purpose: the RFC lets a server add members, and an error body
// that fails to parse must not hide the HTTP status.
export const problemSchema = z.looseObject({
  title: z.string().optional(),
  status: z.int().optional(),
  detail: z.string().optional(),
  errors: z.array(z.looseObject({ message: z.string().optional(), location: z.string().optional() })).optional(),
})
export type Problem = z.infer<typeof problemSchema>
