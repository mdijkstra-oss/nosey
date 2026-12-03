import { describe, expect, it } from 'vitest'
import { createTabKeys, SINGLE_TAB_KEY } from './tab-keys.ts'

describe('tab keys', () => {
  it('uses the tab id when the sender has one', () => {
    // 📦 Given fresh tab keys
    const keys = createTabKeys()

    // ⚡ When the sender and tabs.onUpdated give tab 7
    const result = [keys.fromSender(7), keys.fromTabsApi(7)]

    // ✅ Then both use key "7"
    expect(result).toEqual(['7', '7'])
  })

  it('switches every source to one key once a sender has no tab id', () => {
    // 📦 Given fresh tab keys
    const keys = createTabKeys()

    // ⚡ When a content message has no sender tab, then tabs.onUpdated reports tab 7
    const result = [keys.fromSender(undefined), keys.fromTabsApi(7), keys.fromSender(7)]

    // ✅ Then all of them use the single key
    expect(result).toEqual([SINGLE_TAB_KEY, SINGLE_TAB_KEY, SINGLE_TAB_KEY])
  })
})
