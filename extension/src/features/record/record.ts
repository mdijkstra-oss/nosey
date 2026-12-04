import type { KeyEvent } from '@nosey/api'

export type LogEntry = KeyEvent & { readonly session_id: string }

/**
 * Writes each key event to the Webfuse audit log. Webfuse sends the entry to the backend as a
 * client_log_added webhook and retries it, so the extension keeps no queue (architecture/EXTENSION.md, Record).
 * Entries go out one at a time, in capture order.
 */
export function createRecorder(
  log: (entry: LogEntry) => unknown,
  readSessionId: () => Promise<string>,
): (event: KeyEvent) => Promise<void> {
  let sessionId: string | undefined
  let last: Promise<void> = Promise.resolve()

  const recordOne = async (event: KeyEvent): Promise<void> => {
    try {
      sessionId ??= await readSessionId()
      await log({ ...event, session_id: sessionId })
    } catch (error) {
      console.warn('nosey: record: could not write the event to the audit log, dropped it', event.kind, event.id, error)
    }
  }

  return (event) => (last = last.then(() => recordOne(event)))
}
