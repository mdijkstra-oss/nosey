import type { KeyEvent } from '@nosey/api'

// The only message from the content script to the background.
export type ContentMessage = { readonly type: 'key_event'; readonly event: KeyEvent }

// The background cannot see the sender, so it checks the shape it reads. The backend checks the event itself,
// when it arrives in the client_log_added webhook.
export function isContentMessage(raw: unknown): raw is ContentMessage {
  if (typeof raw !== 'object' || raw === null) return false
  const message = raw as Record<string, unknown>
  return message['type'] === 'key_event' && typeof message['event'] === 'object' && message['event'] !== null
}
