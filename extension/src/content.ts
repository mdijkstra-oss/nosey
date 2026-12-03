import { classify } from './features/classify/classify.ts'
import { startCapture } from './features/capture/capture.ts'
import { startUrlSources } from './features/capture/url-sources.ts'
import { createActivity } from './features/activity/store.ts'
import { createOverlay } from './features/activity/overlay.ts'
import { contentBrowser } from './shared/browser/browser.ts'
import type { ContentMessage } from './shared/messages/messages.ts'
import { globalTimers } from './shared/timers/timers.ts'

const browser = contentBrowser()
const now = (): Date => new Date()
const newId = (): string => crypto.randomUUID()

const send = (message: ContentMessage): void => {
  browser.sendMessage(message).catch((error: unknown) => {
    console.warn('nosey: message to the background failed', error)
  })
}

const overlay = createOverlay(document)
const activity = createActivity({
  render: (model) => {
    overlay.render(model)
  },
  requestFrame: (callback) => requestAnimationFrame(callback),
})

startCapture({
  document,
  ignore: overlay.host,
  timers: globalTimers,
  now,
  newId,
  onActivity: (event) => {
    activity.dispatch({ type: 'activity_captured', event })
    const keyEvent = classify(event)
    if (keyEvent !== null) send({ type: 'key_event', event: keyEvent })
  },
})

startUrlSources({
  window,
  document,
  timers: globalTimers,
  now,
  onCandidate: (url, at) => {
    activity.dispatch({ type: 'url_observed', id: newId(), url, at })
    send({ type: 'url_candidate', url, at })
  },
})
