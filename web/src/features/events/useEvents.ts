import { onScopeDispose, watch, type Ref } from 'vue'
import { errorMessage, type ApiClient } from '../../shared/api/client'
import type { Filters } from '../../shared/api/filters'
import type { Session } from '../../shared/api/schemas'
import { openStream } from '../../shared/api/stream'
import { assertNever } from '../../shared/elm/types'
import { createStore } from '../../shared/elm/store'
import type { EventsEffect, EventsMsg } from './msg'
import { init, update } from './update'

export interface EventsHooks {
  onEventArrived(): void
  onSession(session: Session): void
  onStreamResumed(): void
}

const PAGE_SIZE = 100

/** The log list. Owns the SSE stream, which also carries the session messages for the sessions panel. */
export function useEvents(filters: Readonly<Ref<Filters>>, api: ApiClient, hooks: EventsHooks) {
  let closeStream: (() => void) | null = null
  let pageRequest: AbortController | null = null

  const run = (effect: EventsEffect, dispatch: (msg: EventsMsg) => void): void => {
    switch (effect.type) {
      case 'FetchFirstPage': {
        pageRequest?.abort()
        const request = new AbortController()
        pageRequest = request
        api.events({ filters: effect.filters, limit: PAGE_SIZE }, request.signal).then(
          (page) => { dispatch({ type: 'FirstPageLoaded', generation: effect.generation, page }) },
          (error: unknown) => {
            if (!request.signal.aborted) dispatch({ type: 'FirstPageFailed', generation: effect.generation, error: errorMessage(error) })
          },
        )
        return
      }
      case 'FetchMore':
        api.events({ filters: effect.filters, cursor: effect.cursor, limit: PAGE_SIZE }).then(
          (page) => { dispatch({ type: 'MorePageLoaded', generation: effect.generation, page }) },
          (error: unknown) => { dispatch({ type: 'MorePageFailed', generation: effect.generation, error: errorMessage(error) }) },
        )
        return
      case 'OpenStream':
        closeStream?.()
        closeStream = openStream(api.streamUrl(effect.filters, effect.after), {
          onOpen: () => { dispatch({ type: 'StreamOpened', generation: effect.generation }) },
          onError: (closed) => { dispatch({ type: 'StreamDropped', generation: effect.generation, closed }) },
          onMessage: (message) => {
            if (message.type === 'session') hooks.onSession(message.session)
            else dispatch({ type: 'StreamEventReceived', generation: effect.generation, event: message.event, cursor: message.cursor })
          },
        })
        return
      case 'CloseStream':
        closeStream?.()
        closeStream = null
        return
      case 'NotifyEventArrived':
        hooks.onEventArrived()
        return
      case 'NotifyStreamResumed':
        hooks.onStreamResumed()
        return
      default:
        assertNever(effect)
    }
  }

  const store = createStore(init(filters.value), update, run)
  watch(filters, (next) => { store.dispatch({ type: 'FiltersChanged', filters: next }) })
  onScopeDispose(() => {
    pageRequest?.abort()
    closeStream?.()
  })
  return store
}
