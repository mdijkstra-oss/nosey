import { useRafFn } from '@vueuse/core'
import { errorMessage, type ApiClient } from '../../shared/api/client'
import { emptyFilters } from '../../shared/api/filters'
import { latestRequest } from '../../shared/api/request'
import { createStore } from '../../shared/elm/store'
import { assertNever } from '../../shared/elm/types'
import type { ReplayEffect, ReplayMsg } from './msg'
import { init, update } from './update'

const PAGE_SIZE = 500

export function useReplay(api: Pick<ApiClient, 'events'>) {
  // requestAnimationFrame timestamps share the performance.now() time origin used by the other messages.
  const clock = useRafFn(({ timestamp }) => { store.dispatch({ type: 'Ticked', now: timestamp }) }, { immediate: false })

  const request = latestRequest()

  const run = (effect: ReplayEffect, dispatch: (msg: ReplayMsg) => void): void => {
    switch (effect.type) {
      case 'FetchPage':
        request(
          (signal) => api.events({ filters: { ...emptyFilters, session_id: [effect.sessionId] }, order: 'asc', limit: PAGE_SIZE, cursor: effect.cursor }, signal),
          (page) => { dispatch({ type: 'PageLoaded', generation: effect.generation, page }) },
          (error) => { dispatch({ type: 'PageFailed', generation: effect.generation, error: errorMessage(error) }) },
        )
        return
      case 'StartClock':
        clock.resume()
        return
      case 'StopClock':
        clock.pause()
        return
      default:
        assertNever(effect)
    }
  }

  const store = createStore(init(), update, run)
  return store
}
