import type { EventsPage, Session } from '../../shared/api/schemas'
import type { Speed } from './model'

export type ReplayMsg =
  | { readonly type: 'Started'; readonly session: Session }
  | { readonly type: 'PageLoaded'; readonly generation: number; readonly page: EventsPage }
  | { readonly type: 'PageFailed'; readonly generation: number; readonly error: string }
  | { readonly type: 'RetryRequested' }
  | { readonly type: 'Exited' }
  | { readonly type: 'PlayPressed'; readonly now: number }
  | { readonly type: 'PausePressed'; readonly now: number }
  | { readonly type: 'SpeedChosen'; readonly speed: Speed; readonly now: number }
  | { readonly type: 'Ticked'; readonly now: number }
  | { readonly type: 'ScrubStarted'; readonly positionMs: number }
  | { readonly type: 'ScrubMoved'; readonly positionMs: number }
  | { readonly type: 'ScrubEnded'; readonly positionMs: number; readonly now: number }
  | { readonly type: 'Seeked'; readonly positionMs: number; readonly now: number }

/** The messages of a loaded replay's player. */
export type PlayerMsg = Extract<
  ReplayMsg,
  { readonly type: 'PlayPressed' | 'PausePressed' | 'SpeedChosen' | 'Ticked' | 'ScrubStarted' | 'ScrubMoved' | 'ScrubEnded' | 'Seeked' }
>

export type ReplayEffect =
  | { readonly type: 'FetchPage'; readonly generation: number; readonly sessionId: string; readonly cursor: string | null }
  | { readonly type: 'StartClock' }
  | { readonly type: 'StopClock' }
