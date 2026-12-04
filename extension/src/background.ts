import { createRecorder } from './features/record/record.ts'
import { readSessionId, webfuseApi } from './shared/browser.ts'
import { isContentMessage } from './shared/messages.ts'

const api = webfuseApi()

const record = createRecorder(
  (entry) => api.webfuseSession.log(entry),
  () => readSessionId(api),
)

api.runtime.onMessage.addListener((message) => {
  if (isContentMessage(message)) void record(message.event)
})
