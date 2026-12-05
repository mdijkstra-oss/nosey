import { isActivityState } from './features/activity/tally.ts'
import { createView } from './features/activity/view.ts'
import { webfuseApi } from './shared/browser.ts'
import { isActivityChanged, type ContentMessage } from './shared/messages.ts'

const api = webfuseApi()
const root = document.getElementById('root')
if (root === null) throw new Error('nosey: popup.html has no #root')
const view = createView(root)

const show = (state: unknown): void => {
  if (isActivityState(state)) view.show(state)
}

api.runtime.onMessage.addListener((message) => {
  if (isActivityChanged(message)) show(message.state)
  return undefined
})

api.runtime
  .sendMessage({ type: 'activity_state' } satisfies ContentMessage)
  .then(show)
  .catch((error: unknown) => {
    console.warn('nosey: could not read the activity of the session', error)
  })
