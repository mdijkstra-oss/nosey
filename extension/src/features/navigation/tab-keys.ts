export const SINGLE_TAB_KEY = 'single'

export type TabKeys = {
  fromSender(tabId: number | undefined): string
  fromTabsApi(tabId: number): string
}

// The Webfuse docs do not say if a message sender carries a tab id. Once a content message
// arrives without one, every source uses one key, so tabs.onUpdated and the content script
// cannot report the same navigation under two keys.
export function createTabKeys(): TabKeys {
  let single = false
  return {
    fromSender(tabId) {
      if (tabId === undefined) single = true
      return single || tabId === undefined ? SINGLE_TAB_KEY : String(tabId)
    },
    fromTabsApi(tabId) {
      return single ? SINGLE_TAB_KEY : String(tabId)
    },
  }
}
