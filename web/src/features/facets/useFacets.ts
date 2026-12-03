import { onScopeDispose, watch, type Ref } from 'vue'
import { errorMessage, type ApiClient } from '../../shared/api/client'
import type { Filters } from '../../shared/api/filters'
import { assertNever } from '../../shared/elm/types'
import { createStore } from '../../shared/elm/store'
import type { FacetsEffect, FacetsMsg } from './msg'
import { init, update } from './update'

export function useFacets(filters: Readonly<Ref<Filters>>, api: ApiClient) {
  let timer: ReturnType<typeof setTimeout> | null = null
  let request: AbortController | null = null

  const cancelTimer = (): void => {
    if (timer !== null) clearTimeout(timer)
    timer = null
  }

  const run = (effect: FacetsEffect, dispatch: (msg: FacetsMsg) => void): void => {
    switch (effect.type) {
      case 'Fetch': {
        request?.abort()
        const current = new AbortController()
        request = current
        api.facets(effect.filters, current.signal).then(
          (facets) => { dispatch({ type: 'Loaded', generation: effect.generation, facets }) },
          (error: unknown) => {
            if (!current.signal.aborted) dispatch({ type: 'Failed', generation: effect.generation, error: errorMessage(error) })
          },
        )
        return
      }
      case 'ScheduleRefresh':
        cancelTimer()
        timer = setTimeout(() => {
          timer = null
          dispatch({ type: 'RefreshTimerFired', now: performance.now() })
        }, effect.delayMs)
        return
      case 'CancelRefresh':
        cancelTimer()
        return
      default:
        assertNever(effect)
    }
  }

  const store = createStore(init(filters.value, performance.now()), update, run)
  watch(filters, (next) => { store.dispatch({ type: 'FiltersChanged', filters: next, now: performance.now() }) })
  onScopeDispose(() => {
    cancelTimer()
    request?.abort()
  })
  return {
    ...store,
    eventArrived: (): void => { store.dispatch({ type: 'EventArrived', now: performance.now() }) },
  }
}
