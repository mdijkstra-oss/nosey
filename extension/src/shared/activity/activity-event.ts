export const activityKinds = ['click', 'input', 'change', 'submit', 'focus', 'navigation'] as const

export type ActivityKind = (typeof activityKinds)[number]

export type ActivityTarget = {
  readonly tag: string
  readonly id?: string
  readonly name?: string
  readonly type?: string
  readonly role?: string
  readonly label?: string
}

// Raw form facts read from the DOM at submit time. Classify validates them into the wire shape.
export type SubmittedForm = {
  readonly id?: string
  readonly name?: string
  readonly action?: string
  readonly method: string
  readonly fieldCount: number
}

export type ActivityEvent = {
  readonly id: string
  readonly kind: ActivityKind
  readonly at: string
  readonly url: string
  readonly target?: ActivityTarget
  readonly form?: SubmittedForm
}
