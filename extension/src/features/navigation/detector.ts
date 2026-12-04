import { navigationEventSchema, type NavigationEvent } from '../../shared/contract/ingest.ts'
import { withoutFragment } from '../../shared/url/url.ts'

export type UrlCandidate = {
  readonly tabKey: string
  readonly url: string
  readonly at: string
}

/** The last URL per tab key (without its fragment), and the last emitted navigation. */
export type DetectorState = {
  readonly byTab: ReadonlyMap<string, string>
  readonly last?: { readonly url: string; readonly atMs: number }
}

export const emptyDetector: DetectorState = { byTab: new Map() }

// tabs.onUpdated can report a page under its tab id before the first content message
// switches every source to the single tab key (tab-keys.ts). Seen in a real session on
// 2026-12-04 as two rows for one page load.
export const CROSS_KEY_WINDOW_MS = 2000

export function detect(
  state: DetectorState,
  candidate: UrlCandidate,
  newId: () => string,
): [DetectorState, NavigationEvent | null] {
  const url = withoutFragment(candidate.url)
  if (state.byTab.get(candidate.tabKey) === url) return [state, null]
  const byTab = new Map(state.byTab).set(candidate.tabKey, url)
  const atMs = Date.parse(candidate.at)
  if (state.last?.url === url && Math.abs(atMs - state.last.atMs) <= CROSS_KEY_WINDOW_MS) {
    return [{ ...state, byTab }, null]
  }
  const parsed = navigationEventSchema.safeParse({ id: newId(), kind: 'navigation', at: candidate.at, url: candidate.url })
  if (!parsed.success) return [{ ...state, byTab }, null]
  return [{ byTab, last: { url, atMs } }, parsed.data]
}
