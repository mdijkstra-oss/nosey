import { filtersEqual, type Filters } from '../../shared/api/filters'
import type { AuditEvent } from '../../shared/api/schemas'
import { assertNever } from '../../shared/elm/types'
import type { EventsModel } from './model'
import type { EventsEffect, EventsMsg } from './msg'

type Result = readonly [EventsModel, readonly EventsEffect[]]

export function init(filters: Filters): Result {
  const model: EventsModel = {
    filters,
    generation: 1,
    status: 'loading',
    error: null,
    items: [],
    nextCursor: null,
    loadingMore: false,
    moreError: null,
    stream: 'closed',
    streamCursor: null,
  }
  return [model, [{ type: 'FetchFirstPage', generation: 1, filters }]]
}

function restart(model: EventsModel, filters: Filters): Result {
  const generation = model.generation + 1
  return [
    { ...init(filters)[0], generation },
    [{ type: 'CloseStream' }, { type: 'FetchFirstPage', generation, filters }],
  ]
}

const time = (event: AuditEvent): number => Date.parse(event.occurred_at)

/**
 * Adds a live row at its time slot (newest first). A row older than the loaded range is left for paging, unless the
 * list is complete, so it is not shown twice.
 */
export function insertEvent(items: readonly AuditEvent[], event: AuditEvent, complete: boolean): readonly AuditEvent[] {
  if (items.some((item) => item.id === event.id)) return items
  const at = time(event)
  const index = items.findIndex((item) => time(item) <= at)
  if (index === -1) return complete ? [...items, event] : items
  return [...items.slice(0, index), event, ...items.slice(index)]
}

function appendPage(items: readonly AuditEvent[], page: readonly AuditEvent[]): readonly AuditEvent[] {
  const seen = new Set(items.map((item) => item.id))
  return [...items, ...page.filter((item) => !seen.has(item.id))]
}

export function update(model: EventsModel, msg: EventsMsg): Result {
  const stale = 'generation' in msg && msg.generation !== model.generation
  if (stale) return [model, []]

  switch (msg.type) {
    case 'FiltersChanged':
      return filtersEqual(model.filters, msg.filters) ? [model, []] : restart(model, msg.filters)

    case 'RetryRequested':
      return model.status === 'failed' ? restart(model, model.filters) : [model, []]

    case 'FirstPageLoaded':
      return [
        {
          ...model,
          status: 'ready',
          items: msg.page.items,
          nextCursor: msg.page.next_cursor,
          stream: 'connecting',
          streamCursor: msg.page.head_cursor,
        },
        [{ type: 'OpenStream', generation: model.generation, filters: model.filters, after: msg.page.head_cursor }],
      ]

    case 'FirstPageFailed':
      return [{ ...model, status: 'failed', error: msg.error }, []]

    case 'MoreRequested':
      if (model.status !== 'ready' || model.loadingMore || model.nextCursor === null) return [model, []]
      return [
        { ...model, loadingMore: true, moreError: null },
        [{ type: 'FetchMore', generation: model.generation, filters: model.filters, cursor: model.nextCursor }],
      ]

    case 'MorePageLoaded':
      return [
        { ...model, loadingMore: false, items: appendPage(model.items, msg.page.items), nextCursor: msg.page.next_cursor },
        [],
      ]

    case 'MorePageFailed':
      return [{ ...model, loadingMore: false, moreError: msg.error }, []]

    case 'StreamOpened': {
      const resumed = model.stream === 'reconnecting' || model.stream === 'offline'
      return [{ ...model, stream: 'live' }, resumed ? [{ type: 'NotifyStreamResumed' }] : []]
    }

    case 'StreamDropped':
      if (msg.closed) return [{ ...model, stream: 'offline' }, [{ type: 'CloseStream' }]]
      return [{ ...model, stream: 'reconnecting' }, []]

    case 'StreamRestartRequested':
      if (model.stream !== 'offline') return [model, []]
      return [
        { ...model, stream: 'reconnecting' },
        [{ type: 'OpenStream', generation: model.generation, filters: model.filters, after: model.streamCursor }],
      ]

    case 'StreamEventReceived':
      return [
        {
          ...model,
          items: insertEvent(model.items, msg.event, model.nextCursor === null),
          streamCursor: msg.cursor ?? model.streamCursor,
        },
        [{ type: 'NotifyEventArrived' }],
      ]

    default:
      return assertNever(msg)
  }
}
