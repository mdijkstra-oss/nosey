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

startCapture((event) => {
  send({ type: 'activity', event })
  const keyEvent = classify(event)
  if (keyEvent !== null) send({ type: 'key_event', event: keyEvent })
})

startNavigation((event) => {
  send({ type: 'activity', event: { id: event.id, kind: 'navigation', at: event.at, url: event.url } })
  send({ type: 'key_event', event })
})
