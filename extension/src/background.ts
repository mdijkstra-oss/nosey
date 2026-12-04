import { add, emptyState } from './features/activity/tally.ts'
import { createRecorder } from './features/record/record.ts'
import { activityKinds } from './shared/activity.ts'
import { readSessionId, webfuseApi } from './shared/browser.ts'
import { isContentMessage } from './shared/messages.ts'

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
      if (activityKinds.includes(message.event.kind)) activity = add(activity, message.event)
      return undefined
    case 'activity_state':
      return activity
  }
})
