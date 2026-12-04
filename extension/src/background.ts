import { createBackendClient } from './features/forward/client.ts'
import { createForwarder } from './features/forward/forwarder.ts'
import { readEnv, readSessionId, webfuseApi } from './shared/browser.ts'
import { isContentMessage } from './shared/messages.ts'

const api = webfuseApi()
const backendUrl = readEnv(api, 'backendUrl')
if (backendUrl === undefined || !URL.canParse(backendUrl)) {
  throw new Error('nosey: manifest env "backendUrl" is missing or not a URL')
}

const forwarder = createForwarder(
  createBackendClient(backendUrl, () => readSessionId(api)),
  api.storage.session,
)

api.runtime.onMessage.addListener((message) => {
  if (isContentMessage(message)) forwarder.enqueue(message.event)
})

forwarder.restore().catch(() => {
  console.warn('nosey: could not restore the forward queue from storage.session')
})
