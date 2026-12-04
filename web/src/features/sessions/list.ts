import type { Session } from '@nosey/api'

/** Replaces the session with the same id, or adds it at the front. */
export function upsertSession(items: readonly Session[], session: Session): readonly Session[] {
  const index = items.findIndex((item) => item.session_id === session.session_id)
  if (index === -1) return [session, ...items]
  return items.map((item, i) => (i === index ? session : item))
}

/** The address of the log filtered on one session. The app reads it at start, so it works in a new tab. */
export function sessionHref(session: Session): string {
  return `?${new URLSearchParams({ session_id: session.session_id }).toString()}`
}

type Click = Pick<MouseEvent, 'button' | 'metaKey' | 'ctrlKey' | 'shiftKey' | 'altKey'>

/** A click with a modifier key or another button belongs to the browser: it opens the link in a new tab or window. */
export function isPlainClick(click: Click): boolean {
  return click.button === 0 && !click.metaKey && !click.ctrlKey && !click.shiftKey && !click.altKey
}

/** Live sessions first, then newest start first. */
export function orderedSessions(items: readonly Session[]): readonly Session[] {
  return [...items].sort((a, b) => {
    if ((a.status === 'live') !== (b.status === 'live')) return a.status === 'live' ? -1 : 1
    const byStart = Date.parse(b.started_at) - Date.parse(a.started_at)
    if (byStart !== 0) return byStart
    return a.session_id < b.session_id ? 1 : a.session_id > b.session_id ? -1 : 0
  })
}
