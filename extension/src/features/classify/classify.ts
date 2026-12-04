import type { KeyEvent, KeyEventForm } from '@nosey/api'
import type { ActivityEvent, SubmittedForm } from '../../shared/activity.ts'
import { isHttpUrl } from '../../shared/url.ts'

// Limits of ingest.Form in backend/openapi.json. Page values are cut to fit, so one long form id does not cost the event.
const MAX_FORM_TEXT_LENGTH = 256
const MAX_FORM_FIELD_COUNT = 500
const FORM_METHODS: Readonly<Record<KeyEventForm['method'], true>> = { get: true, post: true, dialog: true }

function isFormMethod(method: string): method is KeyEventForm['method'] {
  return Object.hasOwn(FORM_METHODS, method)
}

function wireForm(form: SubmittedForm): KeyEventForm | null {
  if (!isFormMethod(form.method)) return null
  return {
    ...(form.id === undefined ? {} : { id: form.id.slice(0, MAX_FORM_TEXT_LENGTH) }),
    ...(form.name === undefined ? {} : { name: form.name.slice(0, MAX_FORM_TEXT_LENGTH) }),
    ...(form.action === undefined || !isHttpUrl(form.action) ? {} : { action: form.action }),
    method: form.method,
    field_count: Math.min(form.fieldCount, MAX_FORM_FIELD_COUNT),
  }
}

// Decides which activity goes to the audit log. Only a form submit on an http or https page does.
export function classify(event: ActivityEvent): KeyEvent | null {
  if (event.kind !== 'submit' || event.form === undefined || !isHttpUrl(event.url)) return null
  const form = wireForm(event.form)
  if (form === null) return null
  return { id: event.id, kind: 'form_submitted', at: event.at, url: event.url, form }
}
