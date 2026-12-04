import type { Session } from '../../shared/api/schemas'
import { assertNever, isStale } from '../../shared/elm/types'
import type { Player, ReadyReplay, ReplayModel } from './model'
import type { PlayerMsg, ReplayEffect, ReplayMsg } from './msg'
import { clamp, eventTimes, timelineBounds } from './timeline'

type Result = readonly [ReplayModel, readonly ReplayEffect[]]

export function init(): Result {
  return [{ phase: 'idle', generation: 0 }, []]
}

function start(model: ReplayModel, session: Session): Result {
  const generation = model.generation + 1
  return [
    { phase: 'loading', generation, session, items: [] },
    [{ type: 'StopClock' }, { type: 'FetchPage', generation, sessionId: session.session_id, cursor: null }],
  ]
}

/** Moves the playhead to `now` at the current speed. The caller decides what to do at the end. */
export function advance(player: Player, now: number): Player {
  if (!player.playing || player.lastTickAt === null) return player
  const elapsed = Math.max(0, now - player.lastTickAt) * player.speed
  return { ...player, positionMs: Math.min(player.endMs, player.positionMs + elapsed), lastTickAt: now }
}

function withPlayer(model: ReadyReplay, player: Player, effects: readonly ReplayEffect[] = []): Result {
  return [{ ...model, player }, effects]
}

function updatePlayer(model: ReadyReplay, msg: PlayerMsg): Result {
  const { player } = model
  const clampPosition = (ms: number): number => clamp(ms, player.startMs, player.endMs)

  switch (msg.type) {
    case 'PlayPressed': {
      if (player.playing || player.scrub !== null) return [model, []]
      const atEnd = player.positionMs >= player.endMs
      return withPlayer(
        model,
        { ...player, playing: true, lastTickAt: msg.now, positionMs: atEnd ? player.startMs : player.positionMs },
        [{ type: 'StartClock' }],
      )
    }
    case 'PausePressed':
      if (!player.playing) return [model, []]
      return withPlayer(model, { ...advance(player, msg.now), playing: false, lastTickAt: null }, [{ type: 'StopClock' }])
    case 'SpeedChosen':
      return withPlayer(model, { ...advance(player, msg.now), speed: msg.speed })
    case 'Ticked': {
      if (!player.playing) return [model, []]
      const next = advance(player, msg.now)
      if (next.positionMs < next.endMs) return withPlayer(model, next)
      return withPlayer(model, { ...next, playing: false, lastTickAt: null }, [{ type: 'StopClock' }])
    }
    case 'ScrubStarted':
      return withPlayer(
        model,
        { ...player, positionMs: clampPosition(msg.positionMs), playing: false, lastTickAt: null, scrub: { resume: player.playing } },
        player.playing ? [{ type: 'StopClock' }] : [],
      )
    case 'ScrubMoved':
      if (player.scrub === null) return [model, []]
      return withPlayer(model, { ...player, positionMs: clampPosition(msg.positionMs) })
    case 'ScrubEnded': {
      if (player.scrub === null) return [model, []]
      const positionMs = clampPosition(msg.positionMs)
      const resume = player.scrub.resume && positionMs < player.endMs
      return withPlayer(
        model,
        { ...player, positionMs, scrub: null, playing: resume, lastTickAt: resume ? msg.now : null },
        resume ? [{ type: 'StartClock' }] : [],
      )
    }
    case 'Seeked':
      if (player.scrub !== null) return [model, []]
      return withPlayer(model, { ...player, positionMs: clampPosition(msg.positionMs), lastTickAt: player.playing ? msg.now : null })
    default:
      return assertNever(msg)
  }
}

export function update(model: ReplayModel, msg: ReplayMsg): Result {
  if (isStale(model, msg)) return [model, []]

  switch (msg.type) {
    case 'Started':
      return start(model, msg.session)

    case 'Exited':
      return model.phase === 'idle' ? [model, []] : [{ phase: 'idle', generation: model.generation + 1 }, [{ type: 'StopClock' }]]

    case 'RetryRequested':
      return model.phase === 'failed' ? start(model, model.session) : [model, []]

    case 'PageLoaded': {
      if (model.phase !== 'loading') return [model, []]
      const items = [...model.items, ...msg.page.items]
      if (msg.page.next_cursor !== null) {
        return [
          { ...model, items },
          [{ type: 'FetchPage', generation: model.generation, sessionId: model.session.session_id, cursor: msg.page.next_cursor }],
        ]
      }
      // The pages come in arrival order. An event from a second tab can arrive after a later one, and the
      // player needs ascending times. The sort is stable, so equal times keep their arrival order.
      const ordered = [...items].sort((a, b) => Date.parse(a.occurred_at) - Date.parse(b.occurred_at))
      const times = eventTimes(ordered)
      const { startMs, endMs } = timelineBounds(model.session, times)
      const player: Player = { startMs, endMs, positionMs: startMs, playing: false, speed: 1, lastTickAt: null, scrub: null }
      return [{ phase: 'ready', generation: model.generation, session: model.session, items: ordered, times, player }, []]
    }

    case 'PageFailed':
      if (model.phase !== 'loading') return [model, []]
      return [{ phase: 'failed', generation: model.generation, session: model.session, error: msg.error }, []]

    case 'PlayPressed':
    case 'PausePressed':
    case 'SpeedChosen':
    case 'Ticked':
    case 'ScrubStarted':
    case 'ScrubMoved':
    case 'ScrubEnded':
    case 'Seeked':
      return model.phase === 'ready' ? updatePlayer(model, msg) : [model, []]

    default:
      return assertNever(msg)
  }
}
