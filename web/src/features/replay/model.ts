import type { AuditEvent, Session } from '../../shared/api/schemas'

export const SPEEDS = [1, 2, 4, 8] as const
export type Speed = (typeof SPEEDS)[number]

export interface Player {
  readonly startMs: number
  readonly endMs: number
  readonly positionMs: number
  readonly playing: boolean
  readonly speed: Speed
  /** Clock time of the last advance while playing. Clock times come from performance.now() and requestAnimationFrame. */
  readonly lastTickAt: number | null
  /** Set while the user drags the playhead; `resume` says whether to play again on release. */
  readonly scrub: { readonly resume: boolean } | null
}

export type ReplayModel =
  | { readonly phase: 'idle'; readonly generation: number }
  | { readonly phase: 'loading'; readonly generation: number; readonly session: Session; readonly items: readonly AuditEvent[] }
  | { readonly phase: 'failed'; readonly generation: number; readonly session: Session; readonly error: string }
  | {
      readonly phase: 'ready'
      readonly generation: number
      readonly session: Session
      /** Oldest first, as the backend returns them with order=asc. */
      readonly items: readonly AuditEvent[]
      /** occurred_at of each item in epoch ms, in the same order. */
      readonly times: readonly number[]
      readonly player: Player
    }

export type ReadyReplay = Extract<ReplayModel, { phase: 'ready' }>
