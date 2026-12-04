import { filtersEqual, type Filters } from '../../shared/api/filters'
import { assertNever } from '../../shared/elm/types'
import type { FacetsModel } from './model'
import type { FacetsEffect, FacetsMsg } from './msg'

type Result = readonly [FacetsModel, readonly FacetsEffect[]]

export function init(filters: Filters): Result {
  return [
    { filters, generation: 1, status: 'loading', error: null, facets: null },
    [{ type: 'Fetch', generation: 1, filters }],
  ]
}

function load(model: FacetsModel): Result {
  const generation = model.generation + 1
  return [{ ...model, generation, status: 'loading' }, [{ type: 'Fetch', generation, filters: model.filters }]]
}

export function update(model: FacetsModel, msg: FacetsMsg): Result {
  switch (msg.type) {
    case 'FiltersChanged':
      return filtersEqual(model.filters, msg.filters) ? [model, []] : load({ ...model, filters: msg.filters })
    case 'RefreshRequested':
      return load(model)
    case 'Loaded':
      if (msg.generation !== model.generation) return [model, []]
      return [{ ...model, status: 'ready', error: null, facets: msg.facets }, []]
    case 'Failed':
      if (msg.generation !== model.generation) return [model, []]
      return [{ ...model, status: 'failed', error: msg.error }, []]
    default:
      return assertNever(msg)
  }
}
