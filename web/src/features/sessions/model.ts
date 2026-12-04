import type { Session } from '../../shared/api/schemas'

export interface SessionsModel {
  readonly generation: number
  readonly status: 'loading' | 'ready' | 'failed'
  readonly error: string | null
  readonly items: readonly Session[]
  readonly nextCursor: string | null
  readonly loadingMore: boolean
  readonly moreError: string | null
}

/** Live sessions first, then newest start first (the backend order within each group). */
export function orderedSessions(items: readonly Session[]): readonly Session[] {
  return [...items].sort((a, b) => {
    if (a.status !== b.status) return a.status === 'live' ? -1 : 1
    const byStart = Date.parse(b.started_at) - Date.parse(a.started_at)
    if (byStart !== 0) return byStart
    return a.session_id < b.session_id ? 1 : a.session_id > b.session_id ? -1 : 0
  })
}
