// The part of the Webfuse extension API that nosey uses (https://dev.webfu.se/extension-api/).

export type WebfuseApi = {
  runtime: {
    sendMessage(message: unknown): Promise<unknown>
    onMessage: { addListener(listener: (message: unknown) => unknown): void }
  }
  /** Opens the popup of the extension (https://dev.webfu.se/extension-structure/, Popup Component). */
  browserAction?: {
    /** keepOpen: "clicking outside the popup will not close it" (https://dev.webfu.se/extension-api/). */
    openPopup(keepOpen?: boolean): unknown
    setPopupPosition(position: { top?: string; right?: string; bottom?: string; left?: string }): unknown
  }
  webfuseSession: {
    getSessionInfo(): Promise<unknown>
    /** Writes a plain JSON object to the session audit log (https://dev.webfu.se/session-api/). */
    log(entry: object): unknown
  }
}

declare const browser: WebfuseApi | undefined
declare const chrome: WebfuseApi | undefined

// The content-script sandbox has `browser` as a scoped name, not as a property of globalThis
// (seen in a real session on 2026-12-04). `chrome` is a documented alias.
export function webfuseApi(): WebfuseApi {
  const api = (typeof browser !== 'undefined' ? browser : undefined) ?? (typeof chrome !== 'undefined' ? chrome : undefined)
  if (api === undefined) throw new Error('nosey: the browser extension API is not available')
  return api
}

export async function readSessionId(api: WebfuseApi): Promise<string> {
  const info = await api.webfuseSession.getSessionInfo()
  const sessionId = (info as { sessionId?: unknown } | null)?.sessionId
  if (typeof sessionId !== 'string' || sessionId === '') throw new Error('nosey: session info has no sessionId')
  return sessionId
}
