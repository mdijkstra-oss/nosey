import type { ActivityEvent, SubmittedForm } from '../../shared/activity/activity-event.ts'
import {
  formSubmittedEventSchema,
  MAX_FORM_FIELD_COUNT,
  MAX_FORM_TEXT_LENGTH,
  type FormSubmittedEvent,
} from '../../shared/contract/ingest.ts'

function wireForm(form: SubmittedForm): Record<string, unknown> {
  return {
    ...(form.id === undefined ? {} : { id: form.id.slice(0, MAX_FORM_TEXT_LENGTH) }),
    ...(form.name === undefined ? {} : { name: form.name.slice(0, MAX_FORM_TEXT_LENGTH) }),
    ...(form.action === undefined || !actionIsValid(form.action) ? {} : { action: form.action }),
    method: form.method,
    field_count: Math.min(form.fieldCount, MAX_FORM_FIELD_COUNT),
  }
}

function actionIsValid(action: string): boolean {
  return formSubmittedEventSchema.shape.form.shape.action.safeParse(action).success
}

// Decides which activity goes to the backend. Only a form submit does. The result is checked
// against the wire schema, so the backend never gets a body it would reject with 400.
export function classify(event: ActivityEvent): FormSubmittedEvent | null {
  if (event.kind !== 'submit' || event.form === undefined) return null
  const parsed = formSubmittedEventSchema.safeParse({
    id: event.id,
    kind: 'form_submitted',
    at: event.at,
    url: event.url,
    form: wireForm(event.form),
  })
  return parsed.success ? parsed.data : null
}
