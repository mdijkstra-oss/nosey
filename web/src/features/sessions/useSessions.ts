import { onScopeDispose } from 'vue'
import { errorMessage, type ApiClient } from '../../shared/api/client'
import { assertNever } from '../../shared/elm/types'
import { createStore } from '../../shared/elm/store'
import type { SessionsEffect, SessionsMsg } from './msg'
import { init, update } from './update'

const PAGE_SIZE = 50

export function useSessions(api: ApiClient) {
  let firstPage: AbortController | null = null

  const run = (effect: SessionsEffect, dispatch: (msg: SessionsMsg) => void): void => {
    switch (effect.type) {
      case 'FetchFirstPage': {
        firstPage?.abort()
        const request = new AbortController()
        firstPage = request
        api.sessions({ limit: PAGE_SIZE }, request.signal).then(
          (page) => { dispatch({ type: 'FirstPageLoaded', generation: effect.generation, page }) },
          (error: unknown) => {
            if (!request.signal.aborted) dispatch({ type: 'FirstPageFailed', generation: effect.generation, error: errorMessage(error) })
          },
        )
        return
      }
      case 'FetchMore':
        api.sessions({ cursor: effect.cursor, limit: PAGE_SIZE }).then(
          (page) => { dispatch({ type: 'MorePageLoaded', generation: effect.generation, page }) },
          (error: unknown) => { dispatch({ type: 'MorePageFailed', generation: effect.generation, error: errorMessage(error) }) },
        )
        return
      default:
        assertNever(effect)
    }
  }

  const store = createStore(init(), update, run)
  onScopeDispose(() => firstPage?.abort())
  return store
}
