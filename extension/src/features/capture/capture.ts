import type { ActivityEvent } from '../../shared/activity.ts'
import { capturedDomTypes, isElement, normalize } from './normalize.ts'

const INPUT_DEBOUNCE_MS = 400

/**
 * Captures page activity. Events whose composed path holds `ignore` come from the overlay and are
 * skipped. Returns a function that stops the capture.
 */
export function startCapture(ignore: Node, onActivity: (event: ActivityEvent) => void): () => void {
  const controller = new AbortController()
  const pendingInput = new Map<Element, ReturnType<typeof setTimeout>>()

  const emit = (event: Event, target: unknown, at: Date): void => {
    const activity = normalize({
      type: event.type,
      target,
      submitter: (event as Partial<SubmitEvent>).submitter,
      id: crypto.randomUUID(),
      at: at.toISOString(),
      url: location.href,
    })
    if (activity !== null) onActivity(activity)
  }

  const debounceInput = (event: Event, target: Element): void => {
    const at = new Date()
    clearTimeout(pendingInput.get(target))
    pendingInput.set(
      target,
      setTimeout(() => {
        pendingInput.delete(target)
        emit(event, target, at)
      }, INPUT_DEBOUNCE_MS),
    )
  }

  const listener = (event: Event): void => {
    const path = event.composedPath()
    if (path.includes(ignore)) return
    const target = path[0] ?? event.target
    if (event.type === 'input' && isElement(target)) debounceInput(event, target)
    else emit(event, target, new Date())
  }

  const options = { capture: true, passive: true, signal: controller.signal }
  for (const type of capturedDomTypes) document.addEventListener(type, listener, options)

  return () => {
    controller.abort()
    for (const id of pendingInput.values()) clearTimeout(id)
  }
}
