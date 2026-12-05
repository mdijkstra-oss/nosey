import type { KeyEvent } from '@nosey/api'
import type { ActivityEvent } from './activity.ts'

/** The messages to the background. The content script sends the two with an event, the popup asks for the state. */
export type ContentMessage =
  | { readonly type: 'key_event'; readonly event: KeyEvent }
  // The background keeps the activity of the session: a content script lives for one page load, and the lifetime
  // of the popup is not guaranteed (architecture/EXTENSION.md, Activity popup).
  | { readonly type: 'activity'; readonly event: ActivityEvent }
  /** The reply is the activity state of the session. */
  | { readonly type: 'activity_state' }

/** From the background to the popup, after each activity event. `state` is the activity state of the session. */
export type ActivityChanged = { readonly type: 'activity_changed'; readonly state: unknown }

const asRecord = (raw: unknown): Record<string, unknown> | null => (typeof raw === 'object' && raw !== null ? (raw as Record<string, unknown>) : null)

// The background cannot see the sender, so it checks the shape it reads. The backend checks a key event itself,
// when it arrives in the client_log_added webhook.
export function isContentMessage(raw: unknown): raw is ContentMessage {
  const message = asRecord(raw)
  if (message === null) return false
  if (message['type'] === 'activity_state') return true
  if (message['type'] !== 'key_event' && message['type'] !== 'activity') return false
  const event = asRecord(message['event'])
  if (event === null) return false
  return message['type'] === 'key_event' || typeof event['kind'] === 'string'
}

export function isActivityChanged(raw: unknown): raw is ActivityChanged {
  return asRecord(raw)?.['type'] === 'activity_changed'
}
