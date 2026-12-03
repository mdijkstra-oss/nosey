import type { ActivityEvent } from '../../shared/activity/activity-event.ts'
import type { TimerId, Timers } from '../../shared/timers/timers.ts'
import { capturedDomTypes, isElement, normalize } from './normalize.ts'

export type CaptureDeps = {
  readonly document: Document
  /** Events whose composed path contains this node are the overlay's own and are skipped. */
  readonly ignore: Node
  readonly timers: Timers
  readonly now: () => Date
  readonly newId: () => string
  readonly onActivity: (event: ActivityEvent) => void
  readonly inputDebounceMs?: number
}

export function startCapture(deps: CaptureDeps): () => void {
  const debounceMs = deps.inputDebounceMs ?? 400
  const pendingInput = new Map<Element, TimerId>()
  const options: AddEventListenerOptions = { capture: true, passive: true }

  const emit = (event: Event, target: unknown, at: Date): void => {
    const activity = normalize({
      type: event.type,
      target,
      submitter: (event as Partial<SubmitEvent>).submitter,
      id: deps.newId(),
      at: at.toISOString(),
      url: deps.document.location.href,
    })
    if (activity !== null) deps.onActivity(activity)
  }

  const listener = (event: Event): void => {
    const path = event.composedPath()
    if (path.includes(deps.ignore)) return
    const target = path[0] ?? event.target
    if (event.type !== 'input' || !isElement(target)) {
      emit(event, target, deps.now())
      return
    }
    const previous = pendingInput.get(target)
    if (previous !== undefined) deps.timers.clearTimeout(previous)
    const at = deps.now()
    pendingInput.set(
      target,
      deps.timers.setTimeout(() => {
        pendingInput.delete(target)
        emit(event, target, at)
      }, debounceMs),
    )
  }

  for (const type of capturedDomTypes) deps.document.addEventListener(type, listener, options)
  return () => {
    for (const type of capturedDomTypes) deps.document.removeEventListener(type, listener, options)
    for (const id of pendingInput.values()) deps.timers.clearTimeout(id)
    pendingInput.clear()
  }
}
