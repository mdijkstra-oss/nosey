import { shallowRef, type Ref, type ShallowRef } from 'vue'
import type { Update } from './types'

export interface Store<Model, Msg> {
  readonly model: Readonly<Ref<Model>>
  dispatch(msg: Msg): void
}

/**
 * Holds one slice model. Effects run after the model is set, so an effect that dispatches sees the new model.
 */
export function createStore<Model, Msg, Effect>(
  init: readonly [Model, readonly Effect[]],
  update: Update<Model, Msg, Effect>,
  run: (effect: Effect, dispatch: (msg: Msg) => void) => void,
): Store<Model, Msg> {
  // Vue's shallowRef type is conditional on its argument, which stays unresolved for a type parameter.
  const model = shallowRef(init[0]) as ShallowRef<Model>
  const dispatch = (msg: Msg): void => {
    const [next, effects] = update(model.value, msg)
    model.value = next
    for (const effect of effects) run(effect, dispatch)
  }
  for (const effect of init[1]) run(effect, dispatch)
  return { model, dispatch }
}
