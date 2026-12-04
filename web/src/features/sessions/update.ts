import type { Session } from '../../shared/api/schemas'
import { assertNever } from '../../shared/elm/types'
import type { SessionsModel } from './model'
import type { SessionsEffect, SessionsMsg } from './msg'

type Result = readonly [SessionsModel, readonly SessionsEffect[]]

export function init(): Result {
  return [
    { generation: 1, status: 'loading', error: null, items: [], nextCursor: null, loadingMore: false, moreError: null },
    [{ type: 'FetchFirstPage', generation: 1 }],
  ]
}

export function upsertSession(items: readonly Session[], session: Session): readonly Session[] {
  const index = items.findIndex((item) => item.session_id === session.session_id)
  if (index === -1) return [session, ...items]
  return items.map((item, i) => (i === index ? session : item))
}

function merge(items: readonly Session[], page: readonly Session[]): readonly Session[] {
  return page.reduce(upsertSession, items)
}

export function update(model: SessionsModel, msg: SessionsMsg): Result {
  if ('generation' in msg && msg.generation !== model.generation) return [model, []]

  switch (msg.type) {
    case 'ReloadRequested': {
      const generation = model.generation + 1
      return [{ ...model, generation, status: 'loading', loadingMore: false, moreError: null }, [{ type: 'FetchFirstPage', generation }]]
    }
    case 'FirstPageLoaded':
      return [{ ...model, status: 'ready', error: null, items: msg.page.items, nextCursor: msg.page.next_cursor }, []]
    case 'FirstPageFailed':
      return [{ ...model, status: 'failed', error: msg.error }, []]
    case 'MoreRequested':
      if (model.status !== 'ready' || model.loadingMore || model.nextCursor === null) return [model, []]
      return [{ ...model, loadingMore: true, moreError: null }, [{ type: 'FetchMore', generation: model.generation, cursor: model.nextCursor }]]
    case 'MorePageLoaded':
      return [{ ...model, loadingMore: false, items: merge(model.items, msg.page.items), nextCursor: msg.page.next_cursor }, []]
    case 'MorePageFailed':
      return [{ ...model, loadingMore: false, moreError: msg.error }, []]
    case 'SessionReceived':
      return [{ ...model, items: upsertSession(model.items, msg.session) }, []]
    default:
      return assertNever(msg)
  }
}
