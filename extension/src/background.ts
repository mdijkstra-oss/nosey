import { cacheSuccess, createBackendClient } from './features/forward/client.ts'
import { createForwarder } from './features/forward/forwarder.ts'
import { storageQueueStore } from './features/forward/queue.ts'
import { detect, emptyDetector, type UrlCandidate } from './features/navigation/detector.ts'
import { createTabKeys } from './features/navigation/tab-keys.ts'
import { backgroundBrowser } from './shared/browser/browser.ts'
import { contentMessageSchema } from './shared/messages/messages.ts'

const browser = backgroundBrowser()
const backendUrl = browser.env('backendUrl')
if (backendUrl === undefined || !URL.canParse(backendUrl)) {
  throw new Error('nosey: manifest env "backendUrl" is missing or not a URL')
}

const forwarder = createForwarder({
  send: createBackendClient({
    backendUrl,
    sessionId: cacheSuccess(() => browser.getSessionId()),
    fetch: (input, init) => globalThis.fetch(input, init),
  }),
  store: storageQueueStore(browser.sessionStorage),
  sleep: (ms) => new Promise((resolve) => setTimeout(resolve, ms)),
  now: () => Date.now(),
  log: (message, event) => {
    console.warn(`nosey: ${message}`, event?.kind ?? '', event?.id ?? '')
  },
})

const tabKeys = createTabKeys()
let detector = emptyDetector

const onCandidate = (candidate: UrlCandidate): void => {
  const [next, navigation] = detect(detector, candidate, () => crypto.randomUUID())
  detector = next
  if (navigation !== null) forwarder.enqueue(navigation)
}

browser.onMessage((raw, sender) => {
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

browser.onTabUrlChanged((tabId, url) => {
  onCandidate({ tabKey: tabKeys.fromTabsApi(tabId), url, at: new Date().toISOString() })
})

forwarder.restore().catch(() => {
  console.warn('nosey: could not restore the forward queue from storage.session')
})
