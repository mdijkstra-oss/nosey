import { onScopeDispose } from 'vue'
import { errorMessage, type ApiClient } from '../../shared/api/client'
import { emptyFilters } from '../../shared/api/filters'
import { assertNever } from '../../shared/elm/types'
import { createStore } from '../../shared/elm/store'
import type { ReplayEffect, ReplayMsg } from './msg'
import { init, PAGE_SIZE, update } from './update'

export function useReplay(api: ApiClient) {
  let frame: number | null = null

  const stopClock = (): void => {
    if (frame !== null) cancelAnimationFrame(frame)
    frame = null
  }

  const run = (effect: ReplayEffect, dispatch: (msg: ReplayMsg) => void): void => {
    switch (effect.type) {
      case 'FetchPage':
        api
          .events({ filters: { ...emptyFilters, session_id: [effect.sessionId] }, order: 'asc', limit: PAGE_SIZE, cursor: effect.cursor })
          .then(
            (page) => { dispatch({ type: 'PageLoaded', generation: effect.generation, page }) },
            (error: unknown) => { dispatch({ type: 'PageFailed', generation: effect.generation, error: errorMessage(error) }) },
          )
        return
      case 'StartClock': {
        if (frame !== null) return
        // requestAnimationFrame timestamps share the performance.now() time origin used by the other messages.
        const tick = (now: number): void => {
          frame = requestAnimationFrame(tick)
          dispatch({ type: 'Ticked', now })
        }
        frame = requestAnimationFrame(tick)
        return
      }
      case 'StopClock':
        stopClock()
        return
      default:
        assertNever(effect)
    }
  }

  const store = createStore(init(), update, run)
  onScopeDispose(stopClock)
  return store
}
