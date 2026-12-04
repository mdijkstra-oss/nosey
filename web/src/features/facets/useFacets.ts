import { useThrottleFn } from '@vueuse/core'
import { onScopeDispose, watch, type Ref } from 'vue'
import { errorMessage, type ApiClient } from '../../shared/api/client'
import type { Filters } from '../../shared/api/filters'
import { createStore } from '../../shared/elm/store'
import type { FacetsEffect, FacetsMsg } from './msg'
import { init, update } from './update'

/** architecture/WEB.md, Data flow: refresh the counts at most once every 2 seconds while events stream in. */
const REFRESH_INTERVAL_MS = 2000

export function useFacets(filters: Readonly<Ref<Filters>>, api: ApiClient) {
  let request: AbortController | null = null

  const run = (effect: FacetsEffect, dispatch: (msg: FacetsMsg) => void): void => {
    request?.abort()
    const current = new AbortController()
    request = current
    api.facets(effect.filters, current.signal).then(
      (facets) => { dispatch({ type: 'Loaded', generation: effect.generation, facets }) },
      (error: unknown) => {
        if (!current.signal.aborted) dispatch({ type: 'Failed', generation: effect.generation, error: errorMessage(error) })
      },
    )
  }

  const store = createStore(init(filters.value), update, run)
  watch(filters, (next) => { store.dispatch({ type: 'FiltersChanged', filters: next }) })
  onScopeDispose(() => request?.abort())
  const refresh = useThrottleFn(() => { store.dispatch({ type: 'RefreshRequested' }) }, REFRESH_INTERVAL_MS, true, true)
  return { ...store, eventArrived: (): void => { void refresh() } }
}
