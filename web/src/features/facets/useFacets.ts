import type { Facets } from '@nosey/api'
import { useThrottleFn } from '@vueuse/core'
import { ref, shallowRef, watch, type Ref } from 'vue'
import { errorMessage, type ApiClient } from '../../shared/api/client'
import { filtersEqual, type Filters } from '../../shared/api/filters'
import { latestRequest } from '../../shared/elm/request'

/** architecture/WEB.md, Data flow: refresh the counts at most once every 2 seconds while events stream in. */
const REFRESH_INTERVAL_MS = 2000

export function useFacets(filters: Readonly<Ref<Filters>>, api: Pick<ApiClient, 'facets'>) {
  /** The last counts. They stay while a refresh loads or fails, so the sidebar does not flicker. */
  const facets = shallowRef<Facets | null>(null)
  const status = ref<'loading' | 'ready' | 'failed'>('loading')
  const error = ref<string | null>(null)
  const request = latestRequest()

  function load(): void {
    status.value = 'loading'
    request(
      (signal) => api.facets(filters.value, signal),
      (loaded) => {
        facets.value = loaded
        status.value = 'ready'
        error.value = null
      },
      (failure) => {
        status.value = 'failed'
        error.value = errorMessage(failure)
      },
    )
  }

  watch(filters, (next, previous) => {
    if (!filtersEqual(next, previous)) load()
  })
  const refresh = useThrottleFn(load, REFRESH_INTERVAL_MS, true, true)
  load()

  return { facets, status, error, eventArrived: (): void => { void refresh() } }
}
