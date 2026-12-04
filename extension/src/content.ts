import { createOverlay } from './features/activity/overlay.ts'
import { createActivity } from './features/activity/store.ts'
import { startCapture } from './features/capture/capture.ts'
import { classify } from './features/classify/classify.ts'
import { startNavigation } from './features/navigation/navigation.ts'
import { webfuseApi } from './shared/browser.ts'
import type { ContentMessage } from './shared/messages.ts'

const api = webfuseApi()

const send = (message: ContentMessage): void => {
  api.runtime.sendMessage(message).catch((error: unknown) => {
    console.warn('nosey: message to the background failed', error)
  })
}

const overlay = createOverlay()
const dispatch = createActivity((model) => {
  overlay.render(model)
})

startCapture(overlay.host, (event) => {
  dispatch({ type: 'activity_captured', event })
  const keyEvent = classify(event)
  if (keyEvent !== null) send({ type: 'key_event', event: keyEvent })
})

startNavigation((event) => {
  dispatch({ type: 'url_observed', id: event.id, url: event.url, at: event.at })
  send({ type: 'key_event', event })
})
