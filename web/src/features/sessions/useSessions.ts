import type { Session, SessionsPage } from '@nosey/api'
import { computed, ref, shallowRef } from 'vue'
import { errorMessage, type ApiClient } from '../../shared/api/client'
import { latestRequest } from '../../shared/api/request'
import { orderedSessions, upsertSession } from './list'

const PAGE_SIZE = 50
/** The largest page of the API. "Live only" loads every live session, so it reads with as few requests as it can. */
const LIVE_PAGE_SIZE = 500

export function useSessions(api: Pick<ApiClient, 'sessions'>) {
  const items = shallowRef<readonly Session[]>([])
  /** On: every session that is live now. Off: the newest sessions, page by page. */
  const liveOnly = ref(false)
  const status = ref<'loading' | 'ready' | 'failed'>('loading')
  const error = ref<string | null>(null)
  const nextCursor = ref<number | null>(null)
  const loadingMore = ref(false)
  const moreError = ref<string | null>(null)
  // One request at a time: a reload aborts an older page in flight.
  const request = latestRequest()

  async function everyLiveSession(signal: AbortSignal): Promise<SessionsPage> {
    const all: Session[] = []
    let cursor: number | null = null
    do {
      const page: SessionsPage = await api.sessions({ status: ['live'], limit: LIVE_PAGE_SIZE, ...(cursor === null ? {} : { cursor }) }, signal)
      all.push(...page.items)
      cursor = page.next_cursor
    } while (cursor !== null)
    return { items: all, next_cursor: null }
  }

  function reload(): void {
    status.value = 'loading'
    loadingMore.value = false
    moreError.value = null
    request(
      (signal) => (liveOnly.value ? everyLiveSession(signal) : api.sessions({ limit: PAGE_SIZE }, signal)),
      (page) => {
        items.value = page.items
        nextCursor.value = page.next_cursor
        status.value = 'ready'
        error.value = null
      },
      (failure) => {
        status.value = 'failed'
        error.value = errorMessage(failure)
      },
    )
  }

  function loadMore(): void {
    const cursor = nextCursor.value
    if (status.value !== 'ready' || loadingMore.value || cursor === null) return
    loadingMore.value = true
    moreError.value = null
    request(
      (signal) => api.sessions({ cursor, limit: PAGE_SIZE }, signal),
      (page) => {
        items.value = page.items.reduce(upsertSession, items.value)
        nextCursor.value = page.next_cursor
        loadingMore.value = false
      },
      (failure) => {
        moreError.value = errorMessage(failure)
        loadingMore.value = false
      },
    )
  }

  function sessionReceived(session: Session): void {
    items.value = upsertSession(items.value, session)
  }

  function setLiveOnly(value: boolean): void {
    if (liveOnly.value === value) return
    liveOnly.value = value
    reload()
  }

  reload()

  return {
    /** Live sessions first, then newest start first. With "Live only", a session leaves the list when the stream reports its end. */
    items: computed(() => orderedSessions(liveOnly.value ? items.value.filter((session) => session.status === 'live') : items.value)),
    liveOnly,
    status,
    error,
    hasMore: computed(() => nextCursor.value !== null),
    loadingMore,
    moreError,
    reload,
    loadMore,
    sessionReceived,
    setLiveOnly,
  }
}
