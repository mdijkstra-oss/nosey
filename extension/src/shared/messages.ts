import type { KeyEvent } from '@nosey/api'

// Messages from the content script to the background.
export type ContentMessage =
  | { readonly type: 'url_candidate'; readonly url: string; readonly at: string }
  | { readonly type: 'key_event'; readonly event: KeyEvent }

// The background cannot see the sender, so it checks the shape it reads. The backend checks the event itself.
export function isContentMessage(raw: unknown): raw is ContentMessage {
  if (typeof raw !== 'object' || raw === null) return false
  const message = raw as Record<string, unknown>
  switch (message['type']) {
    case 'url_candidate':
      return typeof message['url'] === 'string' && typeof message['at'] === 'string'
    case 'key_event':
      return typeof message['event'] === 'object' && message['event'] !== null
    default:
      return false
  }
}
