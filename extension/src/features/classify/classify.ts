import type { ActivityEvent, SubmittedForm } from '../../shared/activity.ts'
import {
  formSubmittedEventSchema,
  httpUrl,
  isFormMethod,
  MAX_FORM_FIELD_COUNT,
  MAX_FORM_TEXT_LENGTH,
  type FormSubmittedEvent,
  type WireForm,
} from '../../shared/contract.ts'

function wireForm(form: SubmittedForm): WireForm | null {
  if (!isFormMethod(form.method)) return null
  return {
    ...(form.id === undefined ? {} : { id: form.id.slice(0, MAX_FORM_TEXT_LENGTH) }),
    ...(form.name === undefined ? {} : { name: form.name.slice(0, MAX_FORM_TEXT_LENGTH) }),
    ...(form.action === undefined || !httpUrl.safeParse(form.action).success ? {} : { action: form.action }),
    method: form.method,
    field_count: Math.min(form.fieldCount, MAX_FORM_FIELD_COUNT),
  }
}

// Decides which activity goes to the backend. Only a form submit does. The result is checked
// against the wire schema, so the backend never gets a body it would reject.
export function classify(event: ActivityEvent): FormSubmittedEvent | null {
  if (event.kind !== 'submit' || event.form === undefined) return null
  const form = wireForm(event.form)
  if (form === null) return null
  const parsed = formSubmittedEventSchema.safeParse({ id: event.id, kind: 'form_submitted', at: event.at, url: event.url, form })
  return parsed.success ? parsed.data : null
}
