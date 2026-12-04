import type { KeyEvent, KeyEventForm } from '@nosey/api'
import type { ActivityEvent, SubmittedForm } from '../../shared/activity.ts'
import { redactUrl } from '../../shared/url.ts'

// Limits of events.Form in backend/openapi.json. Page values are cut to fit, so one long form id does not cost the event.
const MAX_FORM_TEXT_LENGTH = 256
const MAX_FORM_FIELD_COUNT = 500

// The browser submits a form with a missing or invalid method as GET
// (https://html.spec.whatwg.org/multipage/form-control-infrastructure.html#attr-fs-method).
function wireMethod(method: string): KeyEventForm['method'] {
  return method === 'post' || method === 'dialog' ? method : 'get'
}

function wireForm(form: SubmittedForm): KeyEventForm {
  const action = form.action === undefined ? null : redactUrl(form.action)
  return {
    ...(form.id === undefined ? {} : { id: form.id.slice(0, MAX_FORM_TEXT_LENGTH) }),
    ...(form.name === undefined ? {} : { name: form.name.slice(0, MAX_FORM_TEXT_LENGTH) }),
    ...(action === null ? {} : { action }),
    method: wireMethod(form.method),
    field_count: Math.min(form.fieldCount, MAX_FORM_FIELD_COUNT),
  }
}

// Decides which activity goes to the audit log. Only a form submit on an http or https page does.
export function classify(event: ActivityEvent): KeyEvent | null {
  if (event.kind !== 'submit' || event.form === undefined) return null
  const url = redactUrl(event.url)
  if (url === null) return null
  return { id: event.id, kind: 'form_submitted', at: event.at, url, form: wireForm(event.form) }
}
