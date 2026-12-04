import type { KeyEvent } from '@nosey/api'
import type { ActivityEvent } from './activity.ts'

/** The messages from the content script to the background. */
export type ContentMessage =
  | { readonly type: 'key_event'; readonly event: KeyEvent }
  // The background keeps the overlay state of the session: each page load starts a new content script
  // (architecture/EXTENSION.md, Platform facts).
  | { readonly type: 'activity'; readonly event: ActivityEvent }
  /** The reply is the ActivityState of the session. */
  | { readonly type: 'activity_state' }

const hasEvent = (message: Record<string, unknown>): boolean => typeof message['event'] === 'object' && message['event'] !== null

// The background cannot see the sender, so it checks the shape it reads. The backend checks a key event itself,
// when it arrives in the client_log_added webhook.
export function isContentMessage(raw: unknown): raw is ContentMessage {
  if (typeof raw !== 'object' || raw === null) return false
  const message = raw as Record<string, unknown>
  if (message['type'] === 'activity_state') return true
  if (message['type'] !== 'key_event' && message['type'] !== 'activity') return false
  if (!hasEvent(message)) return false
  return message['type'] === 'key_event' || typeof (message['event'] as Record<string, unknown>)['kind'] === 'string'
}
