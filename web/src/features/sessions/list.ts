import type { Session } from '@nosey/api'

/** Replaces the session with the same id, or adds it at the front. */
export function upsertSession(items: readonly Session[], session: Session): readonly Session[] {
  const index = items.findIndex((item) => item.session_id === session.session_id)
  if (index === -1) return [session, ...items]
  return items.map((item, i) => (i === index ? session : item))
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
