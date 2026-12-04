import { useThrottleFn } from '@vueuse/core'
import { watch, type Ref } from 'vue'
import { errorMessage, type ApiClient } from '../../shared/api/client'
import type { Filters } from '../../shared/api/filters'
import { latestRequest } from '../../shared/elm/request'
import { createStore } from '../../shared/elm/store'
import type { FacetsEffect, FacetsMsg } from './msg'
import { init, update } from './update'

/** architecture/WEB.md, Data flow: refresh the counts at most once every 2 seconds while events stream in. */
const REFRESH_INTERVAL_MS = 2000

export function useFacets(filters: Readonly<Ref<Filters>>, api: ApiClient) {
  const request = latestRequest()

  const run = ({ generation, filters }: FacetsEffect, dispatch: (msg: FacetsMsg) => void): void => {
    request(
      (signal) => api.facets(filters, signal),
      (facets) => { dispatch({ type: 'Loaded', generation, facets }) },
      (error) => { dispatch({ type: 'Failed', generation, error: errorMessage(error) }) },
    )
  }

  const store = createStore(init(filters.value), update, run)
  watch(filters, (next) => { store.dispatch({ type: 'FiltersChanged', filters: next }) })
  const refresh = useThrottleFn(() => { store.dispatch({ type: 'RefreshRequested' }) }, REFRESH_INTERVAL_MS, true, true)
  return { ...store, eventArrived: (): void => { void refresh() } }
}
