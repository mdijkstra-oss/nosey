import * as z from 'zod/mini'
import { keyEventSchema } from './contract.ts'

// Messages from the content script to the background.
const urlCandidateMessageSchema = z.strictObject({
  type: z.literal('url_candidate'),
  url: z.string(),
  at: z.iso.datetime({ precision: 3 }),
})

const keyEventMessageSchema = z.strictObject({
  type: z.literal('key_event'),
  event: keyEventSchema,
})

export const contentMessageSchema = z.discriminatedUnion('type', [urlCandidateMessageSchema, keyEventMessageSchema])

export type ContentMessage = z.infer<typeof contentMessageSchema>
