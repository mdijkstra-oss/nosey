import { initialModel, type Model } from './model.ts'
import type { Msg } from './msg.ts'
import { update } from './update.ts'

export type ActivityDeps = {
  readonly render: (model: Model) => void
  readonly requestFrame: (callback: () => void) => void
}

export type Activity = {
  dispatch(msg: Msg): void
  model(): Model
}

// Holds the model and runs the effects of update. Rendering waits for the next animation frame,
// so a burst of events costs one render.
export function createActivity(deps: ActivityDeps): Activity {
  let model = initialModel
  let frameRequested = false
  return {
    dispatch(msg) {
      const [next, effects] = update(model, msg)
      model = next
      if (frameRequested || effects.length === 0) return
      frameRequested = true
      deps.requestFrame(() => {
        frameRequested = false
        deps.render(model)
      })
    },
    model: () => model,
  }
}
