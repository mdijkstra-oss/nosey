import { createOverlay } from './features/activity/overlay.ts'
import { createActivity } from './features/activity/store.ts'
import { startCapture } from './features/capture/capture.ts'
import { startUrlSources } from './features/capture/url-sources.ts'
import { classify } from './features/classify/classify.ts'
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

startUrlSources((url, at) => {
  dispatch({ type: 'url_observed', id: crypto.randomUUID(), url, at })
  send({ type: 'url_candidate', url, at })
})
