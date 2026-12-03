import { navigationEventSchema, type NavigationEvent } from '../../shared/contract/ingest.ts'
import { withoutFragment } from '../../shared/url/url.ts'

export type UrlCandidate = {
  readonly tabKey: string
  readonly url: string
  readonly at: string
}

/** The last URL per tab key, without its fragment. */
export type DetectorState = ReadonlyMap<string, string>

export const emptyDetector: DetectorState = new Map()

export function detect(
  state: DetectorState,
  candidate: UrlCandidate,
  newId: () => string,
): [DetectorState, NavigationEvent | null] {
  const url = withoutFragment(candidate.url)
  if (state.get(candidate.tabKey) === url) return [state, null]
  const next = new Map(state).set(candidate.tabKey, url)
  const parsed = navigationEventSchema.safeParse({ id: newId(), kind: 'navigation', at: candidate.at, url: candidate.url })
  return [next, parsed.success ? parsed.data : null]
}
