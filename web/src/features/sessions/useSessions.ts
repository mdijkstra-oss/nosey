import { errorMessage, type ApiClient } from '../../shared/api/client'
import { latestRequest } from '../../shared/elm/request'
import { createStore } from '../../shared/elm/store'
import { assertNever } from '../../shared/elm/types'
import type { SessionsEffect, SessionsMsg } from './msg'
import { init, update } from './update'

const PAGE_SIZE = 50

export function useSessions(api: ApiClient) {
  const request = latestRequest()

  const run = (effect: SessionsEffect, dispatch: (msg: SessionsMsg) => void): void => {
    const { generation } = effect
    switch (effect.type) {
      case 'FetchFirstPage':
        request(
          (signal) => api.sessions({ limit: PAGE_SIZE }, signal),
          (page) => { dispatch({ type: 'FirstPageLoaded', generation, page }) },
          (error) => { dispatch({ type: 'FirstPageFailed', generation, error: errorMessage(error) }) },
        )
        return
      case 'FetchMore':
        request(
          (signal) => api.sessions({ cursor: effect.cursor, limit: PAGE_SIZE }, signal),
          (page) => { dispatch({ type: 'MorePageLoaded', generation, page }) },
          (error) => { dispatch({ type: 'MorePageFailed', generation, error: errorMessage(error) }) },
        )
        return
      default:
        assertNever(effect)
    }
  }

  return createStore(init(), update, run)
}
