import { filtersEqual, type Filters } from '../../shared/api/filters'
import { assertNever } from '../../shared/elm/types'
import { REFRESH_INTERVAL_MS, type FacetsModel } from './model'
import type { FacetsEffect, FacetsMsg } from './msg'

type Result = readonly [FacetsModel, readonly FacetsEffect[]]

export function init(filters: Filters, now: number): Result {
  return [
    { filters, generation: 1, status: 'loading', error: null, facets: null, lastRequestAt: now, refreshScheduled: false },
    [{ type: 'Fetch', generation: 1, filters }],
  ]
}

function fetchNow(model: FacetsModel, now: number): Result {
  const generation = model.generation + 1
  return [
    { ...model, generation, status: 'loading', lastRequestAt: now, refreshScheduled: false },
    [{ type: 'Fetch', generation, filters: model.filters }],
  ]
}

export function update(model: FacetsModel, msg: FacetsMsg): Result {
  switch (msg.type) {
    case 'FiltersChanged': {
      if (filtersEqual(model.filters, msg.filters)) return [model, []]
      const [next, effects] = fetchNow({ ...model, filters: msg.filters }, msg.now)
      return [next, model.refreshScheduled ? [{ type: 'CancelRefresh' }, ...effects] : effects]
    }
    case 'Loaded':
      if (msg.generation !== model.generation) return [model, []]
      return [{ ...model, status: 'ready', error: null, facets: msg.facets }, []]
    case 'Failed':
      if (msg.generation !== model.generation) return [model, []]
      return [{ ...model, status: 'failed', error: msg.error }, []]
    case 'EventArrived': {
      if (model.refreshScheduled) return [model, []]
      const elapsed = msg.now - model.lastRequestAt
      if (elapsed >= REFRESH_INTERVAL_MS) return fetchNow(model, msg.now)
      return [{ ...model, refreshScheduled: true }, [{ type: 'ScheduleRefresh', delayMs: REFRESH_INTERVAL_MS - elapsed }]]
    }
    case 'RefreshTimerFired':
      return model.refreshScheduled ? fetchNow(model, msg.now) : [model, []]
    default:
      return assertNever(msg)
  }
}
