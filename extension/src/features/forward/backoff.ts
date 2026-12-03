const FIRST_DELAY_MS = 1_000
const MAX_DELAY_MS = 30_000

/** Delay before retry number `attempt` (0-based): 1 s, doubling, at most 30 s. */
export function backoffDelay(attempt: number): number {
  return Math.min(FIRST_DELAY_MS * 2 ** attempt, MAX_DELAY_MS)
}
