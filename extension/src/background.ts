import { createBackendClient } from './features/forward/client.ts'
import { createForwarder } from './features/forward/forwarder.ts'
import { detect, emptyDetector, type UrlCandidate } from './features/navigation/detector.ts'
import { createTabKeys } from './features/navigation/tab-keys.ts'
import { readEnv, readSessionId, webfuseApi } from './shared/browser.ts'
import { contentMessageSchema } from './shared/messages.ts'

const api = webfuseApi()
const backendUrl = readEnv(api, 'backendUrl')
if (backendUrl === undefined || !URL.canParse(backendUrl)) {
  throw new Error('nosey: manifest env "backendUrl" is missing or not a URL')
}

const forwarder = createForwarder(
  createBackendClient(backendUrl, () => readSessionId(api)),
  api.storage.session,
)

const tabKeys = createTabKeys()
let detector = emptyDetector

const onCandidate = (candidate: UrlCandidate): void => {
  const [next, navigation] = detect(detector, candidate, () => crypto.randomUUID())
  detector = next
  if (navigation !== null) forwarder.enqueue(navigation)
}

// The background must not trust a sender it cannot see, so it parses every message.
api.runtime.onMessage.addListener((raw, sender) => {
  const parsed = contentMessageSchema.safeParse(raw)
  if (!parsed.success) return
  const message = parsed.data
  switch (message.type) {
    case 'url_candidate':
      onCandidate({ tabKey: tabKeys.fromSender(sender.tab?.id), url: message.url, at: message.at })
      break
    case 'key_event':
      forwarder.enqueue(message.event)
      break
  }
})

api.tabs.onUpdated.addListener((tabId, { url }) => {
  if (url !== undefined) onCandidate({ tabKey: tabKeys.fromTabsApi(tabId), url, at: new Date().toISOString() })
})

forwarder.restore().catch(() => {
  console.warn('nosey: could not restore the forward queue from storage.session')
})
