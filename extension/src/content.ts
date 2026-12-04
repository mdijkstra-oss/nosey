import { createOverlay } from './features/activity/overlay.ts'
import { isActivityState } from './features/activity/tally.ts'
import { startCapture } from './features/capture/capture.ts'
import { classify } from './features/classify/classify.ts'
import { startNavigation } from './features/navigation/navigation.ts'
import { webfuseApi } from './shared/browser.ts'
import type { ActivityEvent } from './shared/activity.ts'
import type { ContentMessage } from './shared/messages.ts'

const api = webfuseApi()

const send = (message: ContentMessage): void => {
  api.runtime.sendMessage(message).catch((error: unknown) => {
    console.warn('nosey: message to the background failed', error)
  })
}

const overlay = createOverlay()

// Asked before the first event of this page is sent, so the reply does not hold an event of this page.
api.runtime
  .sendMessage({ type: 'activity_state' } satisfies ContentMessage)
  .then((before) => {
    if (isActivityState(before)) overlay.restore(before)
  })
  .catch((error: unknown) => {
    console.warn('nosey: could not read the activity of the session', error)
  })

const show = (event: ActivityEvent): void => {
  overlay.show(event)
  send({ type: 'activity', event })
}

startCapture(overlay.host, (event) => {
  show(event)
  const keyEvent = classify(event)
  if (keyEvent !== null) send({ type: 'key_event', event: keyEvent })
})

startNavigation((event) => {
  show({ id: event.id, kind: 'navigation', at: event.at, url: event.url })
  send({ type: 'key_event', event })
})
