import { useEventListener } from '@vueuse/core'
import { createStore } from '../shared/elm/store'
import type { AppModel } from './model'
import type { AppEffect, AppMsg } from './msg'
import { init, update } from './update'

/** Owns the filters and keeps them in the page URL, so a reload or a shared link shows the same view. */
export function useApp() {
  const run = (effect: AppEffect): void => {
    if (effect.search !== window.location.search) {
      window.history.pushState(null, '', `${window.location.pathname}${effect.search}`)
    }
  }
  const store = createStore<AppModel, AppMsg, AppEffect>(init(window.location.search), update, run)
  // Only back and forward fire popstate, never pushState, so a filter change of our own does not end a replay.
  useEventListener(window, 'popstate', () => { store.dispatch({ type: 'UrlChanged', search: window.location.search }) })
  return store
}
