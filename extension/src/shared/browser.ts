// The part of the Webfuse extension API that nosey uses (https://dev.webfu.se/extension-api/).

export type MessageSender = { readonly tab?: { readonly id?: number } }

export type StorageArea = {
  get(key: string): Promise<Record<string, unknown>>
  set(items: Record<string, unknown>): Promise<void>
}

export type WebfuseApi = {
  runtime: {
    sendMessage(message: unknown): Promise<unknown>
    onMessage: { addListener(listener: (message: unknown, sender: MessageSender) => void): void }
  }
  tabs: {
    onUpdated: { addListener(listener: (tabId: number, changeInfo: { url?: string }) => void): void }
  }
  storage: { session: StorageArea }
  webfuseSession: {
    getSessionInfo(): Promise<unknown>
    env?: Record<string, unknown>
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

export function readEnv(api: WebfuseApi, key: string): string | undefined {
  const value = api.webfuseSession.env?.[key]
  return typeof value === 'string' ? value : undefined
}
