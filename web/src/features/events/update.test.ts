import { describe, expect, it } from 'vitest'
import { emptyFilters } from '../../shared/api/filters'
import { makeEvent, makePage } from '../../shared/api/testing'
import type { EventsModel } from './model'
import { init, insertEvent, update } from './update'

const t = (seconds: number): string => new Date(Date.UTC(2026, 11, 3, 12, 0, seconds)).toISOString()

function loaded(items = [makeEvent(t(20)), makeEvent(t(10))], nextCursor: string | null = null): EventsModel {
  const [model] = init(emptyFilters)
  return update(model, { type: 'FirstPageLoaded', generation: 1, page: makePage(items, nextCursor, 'head-1') })[0]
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
    const page = makePage([makeEvent(t(5))], 'next-1', 'head-1')

    // ⚡ When the first page arrives
    const [next, effects] = update(model, { type: 'FirstPageLoaded', generation: 1, page })

    // ✅ Then the rows show and the stream starts at the head of the page
    expect(next.items).toEqual(page.items)
    expect(next.nextCursor).toBe('next-1')
    expect(next.stream).toBe('connecting')
    expect(effects).toEqual([{ type: 'OpenStream', generation: 1, filters: emptyFilters, after: 'head-1' }])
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

  it('adds a live row at the top and tells the facets', () => {
    // 📦 Given a loaded slice
    const model = loaded()
    const event = makeEvent(t(30))

    // ⚡ When the stream sends a newer event
    const [next, effects] = update(model, { type: 'StreamEventReceived', generation: 1, event, cursor: 'c-30' })

    // ✅ Then it is first, the stream cursor moves, and the facets hear of it
    expect(next.items[0]).toBe(event)
    expect(next.streamCursor).toBe('c-30')
    expect(effects).toEqual([{ type: 'NotifyEventArrived' }])
  })

  it('places a late event in its time slot and ignores a repeat', () => {
    // 📦 Given rows at 30, 20 and 10 seconds
    const [a, b, c] = [makeEvent(t(30)), makeEvent(t(20)), makeEvent(t(10))]
    const late = makeEvent(t(15))

    // ⚡ When a late event and a repeat are inserted
    const withLate = insertEvent([a, b, c], late, true)
    const repeated = insertEvent(withLate, late, true)

    // ✅ Then the late event sits between 20 and 10, once
    expect(withLate.map((e) => e.occurred_at)).toEqual([t(30), t(20), t(15), t(10)])
    expect(repeated).toBe(withLate)
  })

  it('leaves an event older than the loaded rows to paging when more pages exist', () => {
    // 📦 Given loaded rows at 20 and 10 seconds
    const rows = [makeEvent(t(20)), makeEvent(t(10))]
    const old = makeEvent(t(1))

    // ⚡ When an older event is inserted with and without more pages
    const partial = insertEvent(rows, old, false)
    const complete = insertEvent(rows, old, true)

    // ✅ Then it is added only to the complete list
    expect(partial).toBe(rows)
    expect(complete.at(-1)).toBe(old)
  })

  it('requests the next page once, with the cursor', () => {
    // 📦 Given a loaded slice with more pages
    const model = loaded(undefined, 'next-1')

    // ⚡ When the user scrolls to the end twice
    const [loading, effects] = update(model, { type: 'MoreRequested' })
    const [again, moreEffects] = update(loading, { type: 'MoreRequested' })

    // ✅ Then only one request goes out
    expect(effects).toEqual([{ type: 'FetchMore', generation: 1, filters: emptyFilters, cursor: 'next-1' }])
    expect(again).toBe(loading)
    expect(moreEffects).toEqual([])
  })

  it('appends an older page without duplicates', () => {
    // 📦 Given a slice that loads more
    const shared = makeEvent(t(10))
    const model = update(loaded([makeEvent(t(20)), shared], 'next-1'), { type: 'MoreRequested' })[0]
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

  it('reloads the sessions after the browser reconnects the stream', () => {
    // 📦 Given a live stream
    const model = update(loaded(), { type: 'StreamOpened', generation: 1 })[0]

    // ⚡ When it drops and opens again
    const [dropped] = update(model, { type: 'StreamDropped', generation: 1, closed: false })
    const [reopened, effects] = update(dropped, { type: 'StreamOpened', generation: 1 })

    // ✅ Then the first open said nothing and the second asks for a session reload
    expect(dropped.stream).toBe('reconnecting')
    expect(reopened.stream).toBe('live')
    expect(effects).toEqual([{ type: 'NotifyStreamResumed' }])
  })

  it('restarts a stream that the browser gave up on from the last cursor', () => {
    // 📦 Given a stream that saw one event and then closed for good
    const live = update(loaded(), { type: 'StreamOpened', generation: 1 })[0]
    const seen = update(live, { type: 'StreamEventReceived', generation: 1, event: makeEvent(t(40)), cursor: 'c-40' })[0]
    const [offline, closeEffects] = update(seen, { type: 'StreamDropped', generation: 1, closed: true })

    // ⚡ When the user asks to reconnect
    const [next, effects] = update(offline, { type: 'StreamRestartRequested' })

    // ✅ Then a new stream opens after the last seen row
    expect(offline.stream).toBe('offline')
    expect(closeEffects).toEqual([{ type: 'CloseStream' }])
    expect(next.stream).toBe('reconnecting')
    expect(effects).toEqual([{ type: 'OpenStream', generation: 1, filters: emptyFilters, after: 'c-40' }])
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
