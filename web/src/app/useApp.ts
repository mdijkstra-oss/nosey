import type { Session } from '@nosey/api'
import { useEventListener } from '@vueuse/core'
import type { ApiClient } from '../shared/api/client'
import { createStore } from '../shared/elm/store'
import { assertNever } from '../shared/elm/types'
import type { AppModel } from './model'
import type { AppEffect, AppMsg } from './msg'
import { init, update } from './update'

/** Owns the filters and the replay, and keeps them in the page URL, so a reload or a shared link shows the same view. */
export function useApp(api: Pick<ApiClient, 'sessions'>) {
  const run = (effect: AppEffect, dispatch: (msg: AppMsg) => void): void => {
    switch (effect.type) {
      case 'PushUrl':
        if (effect.search !== window.location.search) {
          window.history.pushState(null, '', `${window.location.pathname}${effect.search}`)
        }
        return
      case 'FetchReplaySession': {
        const { sessionId } = effect
        const loaded = (session: Session | null): void => {
          dispatch({ type: 'ReplaySessionLoaded', sessionId, session })
        }
        // A failed request leaves the session filter of the URL in place, and the user can start the replay by hand.
        api.sessions({ session_id: [sessionId], limit: 1 }).then((page) => { loaded(page.items[0] ?? null) }, () => { loaded(null) })
        return
      }
      default:
        assertNever(effect)
    }
  }
  const store = createStore<AppModel, AppMsg, AppEffect>(init(window.location.search), update, run)
  // Only back and forward fire popstate, never pushState, so a filter change of our own does not end a replay.
  useEventListener(window, 'popstate', () => { store.dispatch({ type: 'UrlChanged', search: window.location.search }) })
  return store
}
