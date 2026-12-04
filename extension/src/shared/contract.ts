// zod/mini tree-shakes; the classic API puts about 450 KB into each bundle.
import * as z from 'zod/mini'

// Limits mirror architecture/BACKEND.md (Ingest body). The backend rejects anything outside them with a 4xx.
const MAX_URL_LENGTH = 2048
export const MAX_FORM_TEXT_LENGTH = 256
export const MAX_FORM_FIELD_COUNT = 500

const formMethods = ['get', 'post', 'dialog'] as const

export const httpUrl = z.url({ protocol: /^https?$/ }).check(z.maxLength(MAX_URL_LENGTH))
const formText = z.string().check(z.maxLength(MAX_FORM_TEXT_LENGTH))

const formSchema = z.strictObject({
  id: z.optional(formText),
  name: z.optional(formText),
  action: z.optional(httpUrl),
  method: z.enum(formMethods),
  field_count: z.int().check(z.minimum(0), z.maximum(MAX_FORM_FIELD_COUNT)),
})

const common = {
  id: z.uuid(),
  at: z.iso.datetime({ precision: 3 }),
  url: httpUrl,
}

export const navigationEventSchema = z.strictObject({
  ...common,
  kind: z.literal('navigation'),
})

export const formSubmittedEventSchema = z.strictObject({
  ...common,
  kind: z.literal('form_submitted'),
  form: formSchema,
})

export const keyEventSchema = z.discriminatedUnion('kind', [navigationEventSchema, formSubmittedEventSchema])

export type KeyEvent = z.infer<typeof keyEventSchema>
export type NavigationEvent = z.infer<typeof navigationEventSchema>
export type FormSubmittedEvent = z.infer<typeof formSubmittedEventSchema>
export type WireForm = z.input<typeof formSchema>
export type FormMethod = (typeof formMethods)[number]

export function isFormMethod(method: string): method is FormMethod {
  return (formMethods as readonly string[]).includes(method)
}
