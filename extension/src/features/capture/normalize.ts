import type { ActivityEvent, ActivityKind, ActivityTarget, SubmittedForm } from '../../shared/activity/activity-event.ts'

const kindByDomType: Readonly<Record<string, ActivityKind>> = {
  click: 'click',
  input: 'input',
  change: 'change',
  submit: 'submit',
  focusin: 'focus',
}

export const capturedDomTypes = Object.keys(kindByDomType)

const MAX_LABEL_LENGTH = 80

export type DomActivity = {
  readonly type: string
  readonly target: unknown
  readonly submitter?: unknown
  readonly id: string
  readonly at: string
  readonly url: string
}

// Page scripts can shadow element properties: a field named "action" or "getAttribute" replaces
// form.action or form.getAttribute (DOM clobbering). So every read goes through the prototypes.
const getAttribute = (element: Element, name: string): string | null => Element.prototype.getAttribute.call(element, name)
const fieldTags = new Set(['input', 'select', 'textarea'])

function countFields(form: Element): number {
  const walker = document.createTreeWalker(form, NodeFilter.SHOW_ELEMENT)
  let count = 0
  for (let node = walker.nextNode(); node !== null; node = walker.nextNode()) {
    if (fieldTags.has((node as Element).localName)) count += 1
  }
  return count
}

export function isElement(value: unknown): value is Element {
  return typeof value === 'object' && value !== null && (value as { nodeType?: unknown }).nodeType === 1
}

function optional<K extends string>(key: K, value: string | null | undefined): Partial<Record<K, string>> {
  return value === null || value === undefined || value === '' ? {} : ({ [key]: value } as Record<K, string>)
}

function labelOf(element: Element): string | undefined {
  const aria = getAttribute(element, 'aria-label')
  const text = aria ?? labelTextOf(element)
  const trimmed = text?.replace(/\s+/g, ' ').trim()
  return trimmed === undefined || trimmed === '' ? undefined : trimmed.slice(0, MAX_LABEL_LENGTH)
}

function labelTextOf(element: Element): string | undefined {
  const labels = (element as { labels?: NodeListOf<HTMLLabelElement> | null }).labels
  return labels?.[0]?.textContent ?? undefined
}

// Reads names and attributes only. Never a field value: the extension must not collect what users type.
export function describeTarget(element: Element): ActivityTarget {
  return {
    tag: element.localName,
    ...optional('id', getAttribute(element, 'id')),
    ...optional('name', getAttribute(element, 'name')),
    ...optional('type', getAttribute(element, 'type')),
    ...optional('role', getAttribute(element, 'role')),
    ...optional('label', labelOf(element)),
  }
}

function resolveUrl(raw: string, base: string): string | undefined {
  try {
    return new URL(raw, base).href
  } catch {
    return undefined
  }
}

export function describeForm(form: Element, submitter: Element | null, baseUrl: string): SubmittedForm {
  const action = (submitter && getAttribute(submitter, 'formaction')) ?? getAttribute(form, 'action') ?? ''
  const method = (submitter && getAttribute(submitter, 'formmethod')) ?? getAttribute(form, 'method') ?? 'get'
  const resolved = resolveUrl(action, baseUrl)
  return {
    ...optional('id', getAttribute(form, 'id')),
    ...optional('name', getAttribute(form, 'name')),
    ...optional('action', resolved),
    method: method.toLowerCase(),
    fieldCount: countFields(form),
  }
}

export function normalize(activity: DomActivity): ActivityEvent | null {
  const kind = kindByDomType[activity.type]
  if (kind === undefined || !isElement(activity.target)) return null
  const target = activity.target
  const submitter = isElement(activity.submitter) ? activity.submitter : null
  return {
    id: activity.id,
    kind,
    at: activity.at,
    url: activity.url,
    target: describeTarget(target),
    ...(kind === 'submit' && target.localName === 'form' ? { form: describeForm(target, submitter, activity.url) } : {}),
  }
}
