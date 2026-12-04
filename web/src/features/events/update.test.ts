import { describe, expect, it } from 'vitest'
import { emptyFilters } from '../../shared/api/filters'
import { makeEvent, makePage } from '../../testing/builders'
import type { EventsModel } from './model'
import { init, insertEvent, update } from './update'

const t = (seconds: number): string => new Date(Date.UTC(2026, 11, 3, 12, 0, seconds)).toISOString()

function loaded(items = [makeEvent(t(20)), makeEvent(t(10))], nextCursor: number | null = null): EventsModel {
  const [model] = init(emptyFilters)
  return update(model, { type: 'FirstPageLoaded', generation: 1, page: makePage(items, nextCursor, 50) })[0]
}

describe('events update', () => {
  it('fetches the first page at start', () => {
    // 📦 Given filters from the URL
    const filters = { ...emptyFilters, kind: ['navigation' as const] }

    // ⚡ When the slice starts
    const [model, effects] = init(filters)

    // ✅ Then it loads the first page for those filters
    expect(model.status).toBe('loading')
    expect(effects).toEqual([{ type: 'FetchFirstPage', generation: 1, filters }])
  })

  it('opens the stream after the first page with after=head_cursor', () => {
    // 📦 Given a slice that is loading
    const [model] = init(emptyFilters)
    const page = makePage([makeEvent(t(5))], 40, 50)

    // ⚡ When the first page arrives
    const [next, effects] = update(model, { type: 'FirstPageLoaded', generation: 1, page })

    // ✅ Then the rows show and the stream starts at the head of the page
    expect(next.items).toEqual(page.items)
    expect(next.nextCursor).toBe(40)
    expect(next.stream).toBe('connecting')
    expect(effects).toEqual([{ type: 'OpenStream', generation: 1, filters: emptyFilters, after: 50 }])
  })

  it('closes the stream and starts again when the filters change', () => {
    // 📦 Given a loaded slice
    const model = loaded()
    const filters = { ...emptyFilters, host: ['a.example'] }

    // ⚡ When the filters change
    const [next, effects] = update(model, { type: 'FiltersChanged', filters })

    // ✅ Then the list resets under a new generation
    expect(next.generation).toBe(2)
    expect(next.items).toEqual([])
    expect(next.status).toBe('loading')
    expect(effects).toEqual([{ type: 'CloseStream' }, { type: 'FetchFirstPage', generation: 2, filters }])
  })

  it('does nothing when the filters are equal', () => {
    // 📦 Given a loaded slice
    const model = loaded()

    // ⚡ When equal filters arrive as a new object
    const [next, effects] = update(model, { type: 'FiltersChanged', filters: { ...emptyFilters } })

    // ✅ Then nothing changes
    expect(next).toBe(model)
    expect(effects).toEqual([])
  })

  it('drops a page from an older generation', () => {
    // 📦 Given a slice whose filters changed while a page was loading
    const [model] = init(emptyFilters)
    const [changed] = update(model, { type: 'FiltersChanged', filters: { ...emptyFilters, host: ['x'] } })

    // ⚡ When the old page arrives
    const [next, effects] = update(changed, { type: 'FirstPageLoaded', generation: 1, page: makePage([makeEvent(t(1))]) })

    // ✅ Then it is ignored
    expect(next).toBe(changed)
    expect(effects).toEqual([])
  })

  it('adds a live row at the top, highlights it, and tells the facets', () => {
    // 📦 Given a loaded slice
    const model = loaded([makeEvent(t(20), { seq: 49 }), makeEvent(t(10), { seq: 48 })])
    const event = makeEvent(t(30), { seq: 51 })

    // ⚡ When the stream sends a newer event
    const [next, effects] = update(model, { type: 'StreamEventReceived', generation: 1, event, seq: 51 })

    // ✅ Then it is first and the only highlighted row, the stream cursor moves, and the facets hear of it
    expect(next.items[0]).toBe(event)
    expect([...next.fresh]).toEqual([event.id])
    expect(next.streamCursor).toBe(51)
    expect(effects).toEqual([{ type: 'NotifyEventArrived' }])
  })

  it('puts a row that arrives late at its place by time', () => {
    // 📦 Given rows of 12:00:20 and 12:00:10, and a retried delivery of 12:00:15 that arrived after both
    const rows = [makeEvent(t(20), { seq: 50 }), makeEvent(t(10), { seq: 49 })]
    const late = makeEvent(t(15), { seq: 51 })

    // ⚡ When the stream sends the late row
    const [next] = update(loaded(rows), { type: 'StreamEventReceived', generation: 1, event: late, seq: 51 })

    // ✅ Then it stands between its neighbours by time, not at the top, and it is highlighted
    expect(next.items.map((item) => item.seq)).toEqual([50, 51, 49])
    expect(next.fresh.has(late.id)).toBe(true)
  })

  it('sorts a page by time, and rows of one time by seq', () => {
    // 📦 Given a page in arrival order, where the newest arrival has the oldest time
    const [model] = init(emptyFilters)
    const page = makePage([makeEvent(t(5), { seq: 43 }), makeEvent(t(20), { seq: 42 }), makeEvent(t(20), { seq: 41 })], null, 50)

    // ⚡ When the page arrives
    const [next] = update(model, { type: 'FirstPageLoaded', generation: 1, page })

    // ✅ Then the rows are in time order, newest first
    expect(next.items.map((item) => item.seq)).toEqual([42, 41, 43])
  })

  it('moves the paging cursor above a late row that leaves the window', () => {
    // 📦 Given a full window of two rows, and a late row that is older than both
    const model = { ...loaded([makeEvent(t(20), { seq: 49 }), makeEvent(t(10), { seq: 48 })]), window: 2 }
    const late = makeEvent(t(1), { seq: 51 })

    // ⚡ When the stream sends the late row
    const [next] = update(model, { type: 'StreamEventReceived', generation: 1, event: late, seq: 51 })

    // ✅ Then the row is outside the window, and the next page starts above it
    expect(next.items.map((item) => item.seq)).toEqual([49, 48])
    expect(next.nextCursor).toBe(52)
  })

  it('ignores a repeat of a row it holds', () => {
    // 📦 Given loaded rows
    const [a, b] = [makeEvent(t(20)), makeEvent(t(10))]

    // ⚡ When the stream resends one of them
    const next = insertEvent([a, b], b, 49, null)

    // ✅ Then the list does not change
    expect(next).toEqual([a, b])
  })

  it('leaves a row below the loaded seq range to paging when more pages exist', () => {
    // 📦 Given loaded rows down to seq 40, and a resent row with seq 30 that the list does not hold
    const rows = [makeEvent(t(20), { seq: 41 }), makeEvent(t(10), { seq: 40 })]
    const old = makeEvent(t(1), { seq: 30 })

    // ⚡ When it is inserted with and without more pages
    const partial = insertEvent(rows, old, 30, 40)
    const complete = insertEvent(rows, old, 30, null)

    // ✅ Then only the complete list shows it
    expect(partial).toBe(rows)
    expect(complete.at(-1)).toBe(old)
  })

  it('requests the next page once, with the cursor', () => {
    // 📦 Given a loaded slice with more pages
    const model = loaded(undefined, 40)

    // ⚡ When the user scrolls to the end twice
    const [loading, effects] = update(model, { type: 'MoreRequested' })
    const [again, moreEffects] = update(loading, { type: 'MoreRequested' })

    // ✅ Then only one request goes out
    expect(effects).toEqual([{ type: 'FetchMore', generation: 1, filters: emptyFilters, cursor: 40 }])
    expect(again).toBe(loading)
    expect(moreEffects).toEqual([])
  })

  it('appends an older page without duplicates', () => {
    // 📦 Given a slice that loads more
    const shared = makeEvent(t(10))
    const model = update(loaded([makeEvent(t(20)), shared], 40), { type: 'MoreRequested' })[0]
    const older = makeEvent(t(5))

    // ⚡ When the page arrives with a row that is already shown
    const [next] = update(model, { type: 'MorePageLoaded', generation: 1, page: makePage([shared, older], null) })

    // ✅ Then only the new row is added and paging ends
    expect(next.items.map((e) => e.occurred_at)).toEqual([t(20), t(10), t(5)])
    expect(next.nextCursor).toBeNull()
    expect(next.loadingMore).toBe(false)
  })

  it('does not request more when there is no next page', () => {
    // 📦 Given a loaded slice on its last page
    const model = loaded()

    // ⚡ When more is requested
    const [next, effects] = update(model, { type: 'MoreRequested' })

    // ✅ Then nothing happens
    expect(next).toBe(model)
    expect(effects).toEqual([])
  })

  it('reloads the sessions each time the stream opens', () => {
    // 📦 Given a loaded slice whose stream is connecting
    const model = loaded()

    // ⚡ When the stream opens, drops and opens again
    const [opened, firstEffects] = update(model, { type: 'StreamOpened', generation: 1 })
    const [dropped] = update(opened, { type: 'StreamDropped', generation: 1, closed: false })
    const [reopened, secondEffects] = update(dropped, { type: 'StreamOpened', generation: 1 })

    // ✅ Then each open asks for a session reload, also the first: a change before it is in no stream
    expect(dropped.stream).toBe('reconnecting')
    expect(reopened.stream).toBe('live')
    expect(firstEffects).toEqual([{ type: 'NotifyStreamOpened' }])
    expect(secondEffects).toEqual([{ type: 'NotifyStreamOpened' }])
  })

  it('keeps a window of rows while the stream adds rows, and leaves the older ones to paging', () => {
    // 📦 Given a list that is as long as its window of two rows, on its last page
    const rows = [makeEvent(t(20), { seq: 49 }), makeEvent(t(10), { seq: 48 })]
    const model = { ...loaded(rows), window: 2 }
    const event = makeEvent(t(30), { seq: 51 })

    // ⚡ When the stream sends a newer row
    const [next] = update(model, { type: 'StreamEventReceived', generation: 1, event, seq: 51 })

    // ✅ Then the oldest row leaves the list, and the next page starts above it
    expect(next.items.map((item) => item.seq)).toEqual([51, 49])
    expect(next.nextCursor).toBe(49)
  })

  it('grows the window when the user loads older rows', () => {
    // 📦 Given a list at its window of two rows that loads more
    const model = update({ ...loaded([makeEvent(t(20), { seq: 49 }), makeEvent(t(10), { seq: 48 })], 48), window: 2 }, { type: 'MoreRequested' })[0]
    const page = makePage([makeEvent(t(5), { seq: 47 })], null)

    // ⚡ When the older page arrives, and then a live row
    const [more] = update(model, { type: 'MorePageLoaded', generation: 1, page })
    const [next] = update(more, { type: 'StreamEventReceived', generation: 1, event: makeEvent(t(30), { seq: 51 }), seq: 51 })

    // ✅ Then the window holds the rows the user asked for, and the live row pushes out one row only
    expect(more.window).toBe(3)
    expect(next.items.map((item) => item.seq)).toEqual([51, 49, 48])
    expect(next.nextCursor).toBe(48)
  })

  it('restarts a stream that the browser gave up on from the last cursor', () => {
    // 📦 Given a stream that saw one event and then closed for good
    const live = update(loaded(), { type: 'StreamOpened', generation: 1 })[0]
    const seen = update(live, { type: 'StreamEventReceived', generation: 1, event: makeEvent(t(40)), seq: 52 })[0]
    const [offline, closeEffects] = update(seen, { type: 'StreamDropped', generation: 1, closed: true })

    // ⚡ When the user asks to reconnect
    const [next, effects] = update(offline, { type: 'StreamRestartRequested' })

    // ✅ Then a new stream opens after the last seen row
    expect(offline.stream).toBe('offline')
    expect(closeEffects).toEqual([{ type: 'CloseStream' }])
    expect(next.stream).toBe('reconnecting')
    expect(effects).toEqual([{ type: 'OpenStream', generation: 1, filters: emptyFilters, after: 52 }])
  })

  it('retries a failed first page under a new generation', () => {
    // 📦 Given a failed first page
    const [model] = init(emptyFilters)
    const [failed] = update(model, { type: 'FirstPageFailed', generation: 1, error: 'down' })

    // ⚡ When the user retries
    const [next, effects] = update(failed, { type: 'RetryRequested' })

    // ✅ Then the error shows first and a new request goes out
    expect(failed.error).toBe('down')
    expect(next.status).toBe('loading')
    expect(effects).toContainEqual({ type: 'FetchFirstPage', generation: 2, filters: emptyFilters })
  })
})
