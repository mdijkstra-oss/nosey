import type { Session } from '@nosey/api'
import { computed, ref, shallowRef } from 'vue'
import { errorMessage, type ApiClient } from '../../shared/api/client'
import { latestRequest } from '../../shared/api/request'
import { orderedSessions, upsertSession } from './list'

const PAGE_SIZE = 50

export function useSessions(api: Pick<ApiClient, 'sessions'>) {
  const items = shallowRef<readonly Session[]>([])
  const status = ref<'loading' | 'ready' | 'failed'>('loading')
  const error = ref<string | null>(null)
  const nextCursor = ref<number | null>(null)
  const loadingMore = ref(false)
  const moreError = ref<string | null>(null)
  // One request at a time: a reload aborts an older page in flight.
  const request = latestRequest()

  function reload(): void {
    status.value = 'loading'
    loadingMore.value = false
    moreError.value = null
    request(
      (signal) => api.sessions({ limit: PAGE_SIZE }, signal),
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

  reload()

  return {
    /** Live sessions first, then newest start first. */
    items: computed(() => orderedSessions(items.value)),
    status,
    error,
    hasMore: computed(() => nextCursor.value !== null),
    loadingMore,
    moreError,
    reload,
    loadMore,
    sessionReceived,
  }
}
