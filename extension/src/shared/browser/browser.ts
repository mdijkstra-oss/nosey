import type { ContentMessage } from '../messages/messages.ts'

// Typed wrapper around the Webfuse `browser` global (https://dev.webfu.se/extension-api/).
// Features depend on the narrow interfaces below, so tests pass fakes instead of the global.

export type MessageSender = { readonly tab?: { readonly id?: number } }

export type KeyValueStore = {
  get(key: string): Promise<unknown>
  set(key: string, value: unknown): Promise<void>
}

export type ContentBrowser = {
  sendMessage(message: ContentMessage): Promise<void>
}

export type BackgroundBrowser = {
  onMessage(listener: (message: unknown, sender: MessageSender) => void): void
  onTabUrlChanged(listener: (tabId: number, url: string) => void): void
  readonly sessionStorage: KeyValueStore
  getSessionId(): Promise<string>
  env(key: string): string | undefined
}

type WebfuseGlobal = {
  runtime: {
    sendMessage(message: unknown): Promise<unknown>
    onMessage: { addListener(listener: (message: unknown, sender: MessageSender) => void): void }
  }
  tabs: {
    onUpdated: { addListener(listener: (tabId: number, changeInfo: { url?: string }) => void): void }
  }
  storage: {
    session: {
      get(key: string): Promise<Record<string, unknown>>
      set(items: Record<string, unknown>): Promise<void>
    }
  }
  webfuseSession: {
    getSessionInfo(): Promise<unknown>
    env?: Record<string, unknown>
  }
}

declare const browser: WebfuseGlobal | undefined
declare const chrome: WebfuseGlobal | undefined

// The Webfuse content-script sandbox exposes `browser` as a scoped name, not as a
// property of globalThis (seen in a real session on 2026-12-04), so read the bare
// names first. `chrome` is a documented alias: https://dev.webfu.se/extension-api/
function webfuseGlobal(): WebfuseGlobal {
  const api =
    (typeof browser !== 'undefined' ? browser : undefined) ??
    (typeof chrome !== 'undefined' ? chrome : undefined) ??
    (globalThis as { browser?: WebfuseGlobal }).browser
  if (api === undefined) throw new Error('nosey: the browser extension API is not available')
  return api
}

export function contentBrowser(api: WebfuseGlobal = webfuseGlobal()): ContentBrowser {
  return {
    async sendMessage(message) {
      await api.runtime.sendMessage(message)
    },
  }
}

export function backgroundBrowser(api: WebfuseGlobal = webfuseGlobal()): BackgroundBrowser {
  return {
    onMessage(listener) {
      // Returning nothing tells the runtime that no response follows.
      api.runtime.onMessage.addListener((message, sender) => {
        listener(message, sender)
      })
    },
    onTabUrlChanged(listener) {
      api.tabs.onUpdated.addListener((tabId, changeInfo) => {
        if (typeof changeInfo.url === 'string') listener(tabId, changeInfo.url)
      })
    },
    sessionStorage: {
      async get(key) {
        const items = await api.storage.session.get(key)
        return items[key]
      },
      async set(key, value) {
        await api.storage.session.set({ [key]: value })
      },
    },
    async getSessionId() {
      const info = await api.webfuseSession.getSessionInfo()
      const sessionId = (info as { sessionId?: unknown } | null)?.sessionId
      if (typeof sessionId !== 'string' || sessionId === '') throw new Error('nosey: session info has no sessionId')
      return sessionId
    },
    env(key) {
      const value = api.webfuseSession.env?.[key]
      return typeof value === 'string' ? value : undefined
    },
  }
}
