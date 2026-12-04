import { initialModel, type Model } from './model.ts'
import type { Msg } from './msg.ts'
import { update } from './update.ts'

// Holds the model and runs the effects of update. A burst of events in one animation frame costs one render.
export function createActivity(render: (model: Model) => void): (msg: Msg) => void {
  let model = initialModel
  let frameRequested = false
  return (msg) => {
    const [next, effects] = update(model, msg)
    model = next
    if (frameRequested || effects.length === 0) return
    frameRequested = true
    requestAnimationFrame(() => {
      frameRequested = false
      render(model)
    })
  }
}
