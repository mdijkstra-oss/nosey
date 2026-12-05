import { add, emptyState } from './features/activity/tally.ts'
import { createRecorder } from './features/record/record.ts'
import { activityKinds } from './shared/activity.ts'
import { readSessionId, webfuseApi } from './shared/browser.ts'
import { isContentMessage, type ActivityChanged } from './shared/messages.ts'

const api = webfuseApi()

const record = createRecorder(
  (entry) => api.webfuseSession.log(entry),
  () => readSessionId(api),
)

let activity = emptyState()

// A returned value is the reply to the sender (https://dev.webfu.se/extension-messaging/).
api.runtime.onMessage.addListener((message) => {
  if (!isContentMessage(message)) return undefined
  switch (message.type) {
    case 'key_event':
      void record(message.event)
      return undefined
    case 'activity':
      if (!activityKinds.includes(message.event.kind)) return undefined
      activity = add(activity, message.event)
      // No popup is open: nothing listens, and the next open popup asks for the state.
      api.runtime.sendMessage({ type: 'activity_changed', state: activity } satisfies ActivityChanged).catch(() => undefined)
      return undefined
    case 'activity_state':
      return activity
  }
})

// The popup is the live view of the session, so it opens with the session and stays open while the user works
// in the page. Without these calls the user opens it with the extension button.
try {
  void Promise.resolve(api.browserAction?.setPopupPosition({ right: '16px', bottom: '16px' })).catch(() => undefined)
  void Promise.resolve(api.browserAction?.openPopup(true)).catch(() => undefined)
} catch {
  // An API without browserAction: the capture and the audit log do not need the popup.
}
