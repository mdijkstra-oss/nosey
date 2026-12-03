import * as z from 'zod/mini'
import { keyEventSchema } from '../contract/ingest.ts'

// Messages from the content script to the background. The background parses every message,
// because it must not trust a sender it cannot see.
export const urlCandidateMessageSchema = z.strictObject({
  type: z.literal('url_candidate'),
  url: z.string(),
  at: z.iso.datetime({ precision: 3 }),
})

export const keyEventMessageSchema = z.strictObject({
  type: z.literal('key_event'),
  event: keyEventSchema,
})

export const contentMessageSchema = z.discriminatedUnion('type', [urlCandidateMessageSchema, keyEventMessageSchema])

export type ContentMessage = z.infer<typeof contentMessageSchema>
