import { assert, describe, expect, it } from 'vitest'
import { makeEvent, makePage, makeSession } from '../../testing/builders'
import type { ReadyReplay, ReplayModel } from './model'
import { init, update } from './update'

const T0 = Date.parse('2026-12-03T12:00:00.000Z')
const at = (ms: number): string => new Date(T0 + ms).toISOString()
const session = makeSession({ session_id: 's1', ended_at: at(10_000) })

function ready(): ReadyReplay {
  const [loading] = update(init()[0], { type: 'Started', session })
  const page = makePage([makeEvent(at(1000)), makeEvent(at(4000)), makeEvent(at(9000))])
  const [model] = update(loading, { type: 'PageLoaded', generation: 1, page })
  assert(model.phase === 'ready', 'replay did not load')
  return model
}

function playerOf(model: ReplayModel) {
  assert(model.phase === 'ready', `expected ready, got ${model.phase}`)
  return model.player
}

function playing(now: number): ReplayModel {
  return update(ready(), { type: 'PlayPressed', now })[0]
}

describe('replay loading', () => {
  it('stops any clock and fetches the first page oldest first', () => {
    // 📦 Given an idle replay
    const [model] = init()

    // ⚡ When a session replay starts
    const [next, effects] = update(model, { type: 'Started', session })

    // ✅ Then it loads from the start of the session
    expect(next.phase).toBe('loading')
    expect(effects).toEqual([{ type: 'StopClock' }, { type: 'FetchPage', generation: 1, sessionId: 's1', cursor: null }])
  })

  it('follows next_cursor until it is null', () => {
    // 📦 Given a loading replay
    const [loading] = update(init()[0], { type: 'Started', session })
    const first = makePage([makeEvent(at(1000))], 17)
    const second = makePage([makeEvent(at(2000))], null)

    // ⚡ When two pages arrive
    const [afterFirst, firstEffects] = update(loading, { type: 'PageLoaded', generation: 1, page: first })
    const [afterSecond, secondEffects] = update(afterFirst, { type: 'PageLoaded', generation: 1, page: second })

    // ✅ Then it asked for the next page once and then became ready with both events
    expect(firstEffects).toEqual([{ type: 'FetchPage', generation: 1, sessionId: 's1', cursor: 17 }])
    expect(secondEffects).toEqual([])
    assert(afterSecond.phase === 'ready')
    expect(afterSecond.items).toHaveLength(2)
  })

  it('becomes ready paused at the start of the track', () => {
    // 📦 Given a session from T0 to T0+10 s
    const expected = { startMs: T0, endMs: T0 + 10_000, positionMs: T0, playing: false, speed: 1, lastTickAt: null, scrub: null }

    // ⚡ When all events loaded
    const model = ready()

    // ✅ Then the player waits at the start
    expect(model.player).toEqual(expected)
    expect(model.times).toEqual([T0 + 1000, T0 + 4000, T0 + 9000])
  })

  it('takes the order and the pace from the browser time, not from the Webfuse time', () => {
    // 📦 Given two events 3 s apart in the browser, whose log entries arrived in the other order, 20 s apart
    const [loading] = update(init()[0], { type: 'Started', session })
    const second = makeEvent(at(1000), { at: at(5000) })
    const first = makeEvent(at(21_000), { at: at(2000) })

    // ⚡ When the page arrives in arrival order
    const [model] = update(loading, { type: 'PageLoaded', generation: 1, page: makePage([second, first]) })

    // ✅ Then the player holds them in browser order, at their browser times
    assert(model.phase === 'ready')
    expect(model.items).toEqual([first, second])
    expect(model.times).toEqual([T0 + 2000, T0 + 5000])
  })

  it('orders the events by their browser time when one arrived late', () => {
    // 📦 Given a loading replay whose page holds a late event after a newer one
    const [loading] = update(init()[0], { type: 'Started', session })
    const page = makePage([makeEvent(at(1000)), makeEvent(at(6000)), makeEvent(at(4000))])

    // ⚡ When the page arrives
    const [model] = update(loading, { type: 'PageLoaded', generation: 1, page })

    // ✅ Then the player gets ascending times
    assert(model.phase === 'ready')
    expect(model.times).toEqual([T0 + 1000, T0 + 4000, T0 + 6000])
  })

  it('ignores a page that arrives after the user left the replay', () => {
    // 📦 Given a replay that was left while loading
    const [loading] = update(init()[0], { type: 'Started', session })
    const [left] = update(loading, { type: 'Exited' })

    // ⚡ When the old page arrives
    const [next, effects] = update(left, { type: 'PageLoaded', generation: 1, page: makePage([]) })

    // ✅ Then it is ignored
    expect(next).toBe(left)
    expect(effects).toEqual([])
  })

  it('shows a failure and retries under a new generation', () => {
    // 📦 Given a failed load
    const [loading] = update(init()[0], { type: 'Started', session })
    const [failed] = update(loading, { type: 'PageFailed', generation: 1, error: 'down' })

    // ⚡ When the user retries
    const [next, effects] = update(failed, { type: 'RetryRequested' })

    // ✅ Then it loads again
    expect(failed.phase).toBe('failed')
    expect(next.phase).toBe('loading')
    expect(effects).toContainEqual({ type: 'FetchPage', generation: 2, sessionId: 's1', cursor: null })
  })
})

describe('replay clock', () => {
  it('starts the clock on play', () => {
    // 📦 Given a paused replay
    const model = ready()

    // ⚡ When the user presses play at clock time 100
    const [next, effects] = update(model, { type: 'PlayPressed', now: 100 })

    // ✅ Then the player runs from clock time 100
    expect(playerOf(next)).toMatchObject({ playing: true, lastTickAt: 100 })
    expect(effects).toEqual([{ type: 'StartClock' }])
  })

  it('moves the playhead by the elapsed time times the speed on each tick', () => {
    // 📦 Given a replay playing at 4x since clock time 100
    const model = update(playing(100), { type: 'SpeedChosen', speed: 4, now: 100 })[0]

    // ⚡ When frames arrive at 116 and 132
    const [first] = update(model, { type: 'Ticked', now: 116 })
    const [second] = update(first, { type: 'Ticked', now: 132 })

    // ✅ Then the playhead moved 64 ms then 128 ms, also through the gap before the first event
    expect(playerOf(first).positionMs).toBe(T0 + 64)
    expect(playerOf(second).positionMs).toBe(T0 + 128)
  })

  it('ignores a frame time earlier than the last tick', () => {
    // 📦 Given a replay playing since clock time 100
    const model = playing(100)

    // ⚡ When a frame reports time 90
    const [next] = update(model, { type: 'Ticked', now: 90 })

    // ✅ Then the playhead does not move back
    expect(playerOf(next).positionMs).toBe(T0)
  })

  it('keeps the time played so far when the speed changes', () => {
    // 📦 Given a replay playing at 1x since clock time 0
    const model = playing(0)

    // ⚡ When the speed changes to 8x at 1000 and a frame comes at 1100
    const [faster] = update(model, { type: 'SpeedChosen', speed: 8, now: 1000 })
    const [next] = update(faster, { type: 'Ticked', now: 1100 })

    // ✅ Then the first second counts at 1x and the next 100 ms at 8x
    expect(playerOf(faster).positionMs).toBe(T0 + 1000)
    expect(playerOf(next).positionMs).toBe(T0 + 1800)
  })

  it('pauses with the playhead at the pause time and stops the clock', () => {
    // 📦 Given a replay playing since clock time 0
    const model = playing(0)

    // ⚡ When the user pauses at 2500 and a stray frame follows
    const [paused, effects] = update(model, { type: 'PausePressed', now: 2500 })
    const [after] = update(paused, { type: 'Ticked', now: 3000 })

    // ✅ Then the playhead stays at 2.5 s
    expect(playerOf(paused)).toMatchObject({ playing: false, positionMs: T0 + 2500, lastTickAt: null })
    expect(effects).toEqual([{ type: 'StopClock' }])
    expect(after).toBe(paused)
  })

  it('stops at the end of the track', () => {
    // 📦 Given a replay playing since clock time 0
    const model = playing(0)

    // ⚡ When a frame comes after the end
    const [next, effects] = update(model, { type: 'Ticked', now: 60_000 })

    // ✅ Then the playhead is at the end and the clock stops
    expect(playerOf(next)).toMatchObject({ positionMs: T0 + 10_000, playing: false })
    expect(effects).toEqual([{ type: 'StopClock' }])
  })

  it('plays from the start again after the end', () => {
    // 📦 Given a replay that reached the end
    const ended = update(playing(0), { type: 'Ticked', now: 60_000 })[0]

    // ⚡ When the user presses play
    const [next] = update(ended, { type: 'PlayPressed', now: 70_000 })

    // ✅ Then it starts at the beginning
    expect(playerOf(next)).toMatchObject({ positionMs: T0, playing: true, lastTickAt: 70_000 })
  })

  it('ignores play while playing and pause while paused', () => {
    // 📦 Given a playing and a paused replay
    const running = playing(0)
    const paused = ready()

    // ⚡ When play and pause are pressed again
    const [a, aEffects] = update(running, { type: 'PlayPressed', now: 10 })
    const [b, bEffects] = update(paused, { type: 'PausePressed', now: 10 })

    // ✅ Then nothing changes
    expect(a).toBe(running)
    expect(b).toBe(paused)
    expect([...aEffects, ...bEffects]).toEqual([])
  })

  it('ignores player messages while idle or loading', () => {
    // 📦 Given an idle and a loading replay
    const [idle] = init()
    const [loading] = update(idle, { type: 'Started', session })

    // ⚡ When play is pressed on both
    const [a] = update(idle, { type: 'PlayPressed', now: 0 })
    const [b] = update(loading, { type: 'PlayPressed', now: 0 })

    // ✅ Then nothing changes
    expect(a).toBe(idle)
    expect(b).toBe(loading)
  })
})

describe('replay scrubbing', () => {
  it('holds the clock while dragging and resumes on release', () => {
    // 📦 Given a playing replay
    const model = playing(0)

    // ⚡ When the user drags from 2 s to 5 s and lets go at clock time 900
    const [down, downEffects] = update(model, { type: 'ScrubStarted', positionMs: T0 + 2000 })
    const [moved] = update(down, { type: 'ScrubMoved', positionMs: T0 + 5000 })
    const [tickWhileDragging] = update(moved, { type: 'Ticked', now: 500 })
    const [up, upEffects] = update(moved, { type: 'ScrubEnded', positionMs: T0 + 5000, now: 900 })

    // ✅ Then the clock stopped, the playhead followed the pointer, and play resumed from 5 s
    expect(downEffects).toEqual([{ type: 'StopClock' }])
    expect(playerOf(moved).positionMs).toBe(T0 + 5000)
    expect(tickWhileDragging).toBe(moved)
    expect(playerOf(up)).toMatchObject({ positionMs: T0 + 5000, playing: true, lastTickAt: 900, scrub: null })
    expect(upEffects).toEqual([{ type: 'StartClock' }])
  })

  it('stays paused after a drag that started paused', () => {
    // 📦 Given a paused replay
    const model = ready()

    // ⚡ When the user drags and lets go
    const [down, downEffects] = update(model, { type: 'ScrubStarted', positionMs: T0 + 3000 })
    const [up, upEffects] = update(down, { type: 'ScrubEnded', positionMs: T0 + 3500, now: 50 })

    // ✅ Then the playhead moved and no clock started
    expect(downEffects).toEqual([])
    expect(playerOf(up)).toMatchObject({ positionMs: T0 + 3500, playing: false })
    expect(upEffects).toEqual([])
  })

  it('keeps the playhead on the track when the pointer leaves it', () => {
    // 📦 Given a drag in progress
    const down = update(ready(), { type: 'ScrubStarted', positionMs: T0 })[0]

    // ⚡ When the pointer goes past both ends
    const [before] = update(down, { type: 'ScrubMoved', positionMs: T0 - 99_000 })
    const [after] = update(down, { type: 'ScrubMoved', positionMs: T0 + 99_000 })

    // ✅ Then the playhead stops at the ends
    expect(playerOf(before).positionMs).toBe(T0)
    expect(playerOf(after).positionMs).toBe(T0 + 10_000)
  })

  it('does not resume when released at the end', () => {
    // 📦 Given a drag that started while playing
    const down = update(playing(0), { type: 'ScrubStarted', positionMs: T0 })[0]

    // ⚡ When the user lets go at the end
    const [up, effects] = update(down, { type: 'ScrubEnded', positionMs: T0 + 99_000, now: 10 })

    // ✅ Then the replay stays paused at the end
    expect(playerOf(up)).toMatchObject({ positionMs: T0 + 10_000, playing: false })
    expect(effects).toEqual([])
  })

  it('ignores moves without a drag', () => {
    // 📦 Given a paused replay
    const model = ready()

    // ⚡ When a pointer move arrives
    const [next] = update(model, { type: 'ScrubMoved', positionMs: T0 + 5000 })

    // ✅ Then nothing changes
    expect(next).toBe(model)
  })

  it('jumps to a clicked event and keeps playing from there', () => {
    // 📦 Given a playing replay
    const model = playing(0)

    // ⚡ When the user clicks the event at 4 s at clock time 300
    const [next, effects] = update(model, { type: 'Seeked', positionMs: T0 + 4000, now: 300 })

    // ✅ Then the playhead is on that event and the clock continues from 300
    expect(playerOf(next)).toMatchObject({ positionMs: T0 + 4000, playing: true, lastTickAt: 300 })
    expect(effects).toEqual([])
  })

  it('stops the clock and goes idle on exit', () => {
    // 📦 Given a playing replay
    const model = playing(0)

    // ⚡ When the user leaves the replay
    const [next, effects] = update(model, { type: 'Exited' })

    // ✅ Then the replay is idle and the clock stops
    expect(next.phase).toBe('idle')
    expect(effects).toEqual([{ type: 'StopClock' }])
  })
})
