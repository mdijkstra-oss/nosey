import { describe, expect, it } from 'vitest'
import { emptyFilters } from '../shared/api/filters'
import { makeSession } from '../testing/builders'
import { init, update } from './update'
import { filtersFromSearch, searchFromFilters } from './url'

describe('app filters and URL sync', () => {
  it('reads the filters from the page URL at start', () => {
    // 📦 Given a shared link
    const search = '?kind=navigation&is_sensitive=true'

    // ⚡ When the app starts
    const [model, effects] = init(search)

    // ✅ Then the filters match the link and the URL is left alone
    expect(model.filters).toEqual({ ...emptyFilters, kind: ['navigation'], is_sensitive: [true] })
    expect(effects).toEqual([])
  })

  it('pushes the URL when a facet is toggled', () => {
    // 📦 Given an app without filters
    const [model] = init('')

    // ⚡ When the user checks a host
    const [next, effects] = update(model, { type: 'FacetToggled', selection: { facet: 'host', value: 'shop.example.com' } })

    // ✅ Then the filter is set and the URL follows
    expect(next.filters.host).toEqual(['shop.example.com'])
    expect(effects).toEqual([{ type: 'PushUrl', search: '?host=shop.example.com' }])
  })

  it('clears every filter and empties the query', () => {
    // 📦 Given an app with filters
    const [model] = init('?kind=navigation&host=a.example')

    // ⚡ When the user clears them
    const [next, effects] = update(model, { type: 'FiltersCleared' })

    // ✅ Then the filters and the query are empty
    expect(next.filters).toEqual(emptyFilters)
    expect(effects).toEqual([{ type: 'PushUrl', search: '' }])
  })

  it('takes the filters from the URL on back and forward, without pushing again', () => {
    // 📦 Given an app with one filter
    const [model] = init('?kind=navigation')

    // ⚡ When the browser goes back to another URL
    const [next, effects] = update(model, { type: 'UrlChanged', search: '?host=b.example' })

    // ✅ Then the filters follow the URL and no new history entry is made
    expect(next.filters).toEqual({ ...emptyFilters, host: ['b.example'] })
    expect(effects).toEqual([])
  })

  it('saves the filters and sets the session filter when a replay starts', () => {
    // 📦 Given an app with filters and an ended session
    const [model] = init('?kind=form_submitted')
    const session = makeSession({ session_id: 's-ended' })

    // ⚡ When the user starts the replay
    const [next, effects] = update(model, { type: 'ReplayRequested', session })

    // ✅ Then only the session filter is active and the old filters are saved
    expect(next.filters).toEqual({ ...emptyFilters, session_id: ['s-ended'] })
    expect(next.replay).toEqual({ session, saved: model.filters })
    expect(effects).toEqual([{ type: 'PushUrl', search: '?session_id=s-ended&replay=s-ended' }])
  })

  it('reads the replay parameter at start and opens the replay when its session arrives', () => {
    // 📦 Given a link to a replay
    const search = '?session_id=s-ended&replay=s-ended'
    const session = makeSession({ session_id: 's-ended' })

    // ⚡ When the app starts and the session loads
    const [model, effects] = init(search)
    const [next, loadedEffects] = update(model, { type: 'ReplaySessionLoaded', sessionId: 's-ended', session })

    // ✅ Then it asks for the session, and then replays it without a new history entry
    expect(model.replay).toBeNull()
    expect(effects).toEqual([{ type: 'FetchReplaySession', sessionId: 's-ended' }])
    expect(next.replay).toEqual({ session, saved: emptyFilters })
    expect(next.filters).toEqual({ ...emptyFilters, session_id: ['s-ended'] })
    expect(loadedEffects).toEqual([])
  })

  it.each([
    ['is live', makeSession({ session_id: 's1', status: 'live', ended_at: null })],
    ['does not exist', null],
  ])('opens no replay from the URL when the session %s', (_, session) => {
    // 📦 Given an app that started from a replay link
    const [model] = init('?session_id=s1&replay=s1')

    // ⚡ When the answer arrives
    const [next, effects] = update(model, { type: 'ReplaySessionLoaded', sessionId: 's1', session })

    // ✅ Then the session filter of the link stays and no replay opens
    expect(next.replay).toBeNull()
    expect(next.pendingReplay).toBeNull()
    expect(next.filters.session_id).toEqual(['s1'])
    expect(effects).toEqual([])
  })

  it('opens the replay again when the user goes forward to its URL', () => {
    // 📦 Given a replay that the user left with the back button
    const [model] = init('')
    const [replaying] = update(model, { type: 'ReplayRequested', session: makeSession({ session_id: 's1' }) })
    const [back] = update(replaying, { type: 'UrlChanged', search: '' })

    // ⚡ When the browser goes forward, and when it reports the URL of a replay that runs
    const [, forwardEffects] = update(back, { type: 'UrlChanged', search: '?session_id=s1&replay=s1' })
    const [same, sameEffects] = update(replaying, { type: 'UrlChanged', search: '?session_id=s1&replay=s1' })

    // ✅ Then the first loads the session again, and the second changes nothing
    expect(forwardEffects).toEqual([{ type: 'FetchReplaySession', sessionId: 's1' }])
    expect(same).toBe(replaying)
    expect(sameEffects).toEqual([])
  })

  it('restores the saved filters when the replay ends', () => {
    // 📦 Given a replay started from filtered view
    const [model] = init('?kind=form_submitted&host=a.example')
    const [replaying] = update(model, { type: 'ReplayRequested', session: makeSession() })

    // ⚡ When the user leaves the replay
    const [next, effects] = update(replaying, { type: 'ReplayExited' })

    // ✅ Then the filters and URL are as before
    expect(next.filters).toEqual(model.filters)
    expect(next.replay).toBeNull()
    expect(effects).toEqual([{ type: 'PushUrl', search: '?kind=form_submitted&host=a.example' }])
  })

  it('keeps the first saved filters when a second replay starts during a replay', () => {
    // 📦 Given a replay that started from a filtered view
    const [model] = init('?host=a.example')
    const [first] = update(model, { type: 'ReplayRequested', session: makeSession({ session_id: 's1' }) })

    // ⚡ When another session replays and the user then exits
    const [second] = update(first, { type: 'ReplayRequested', session: makeSession({ session_id: 's2' }) })
    const [exited] = update(second, { type: 'ReplayExited' })

    // ✅ Then the original filters come back
    expect(second.filters.session_id).toEqual(['s2'])
    expect(exited.filters).toEqual(model.filters)
  })

  it('ignores a replay request for a live session', () => {
    // 📦 Given a live session
    const [model] = init('')
    const live = makeSession({ status: 'live', ended_at: null })

    // ⚡ When a replay is requested for it
    const [next, effects] = update(model, { type: 'ReplayRequested', session: live })

    // ✅ Then nothing changes
    expect(next).toBe(model)
    expect(effects).toEqual([])
  })

  it('starts a replay for a stale session', () => {
    // 📦 Given a session whose end was lost
    const [model] = init('')
    const stale = makeSession({ session_id: 's-stale', status: 'stale', ended_at: null })

    // ⚡ When a replay is requested for it
    const [next] = update(model, { type: 'ReplayRequested', session: stale })

    // ✅ Then the replay opens
    expect(next.replay?.session).toBe(stale)
  })

  it('locks the facets during a replay', () => {
    // 📦 Given a running replay
    const [model] = init('')
    const [replaying] = update(model, { type: 'ReplayRequested', session: makeSession() })

    // ⚡ When a facet is toggled and the filters are cleared
    const [toggled] = update(replaying, { type: 'FacetToggled', selection: { facet: 'kind', value: 'navigation' } })
    const [cleared] = update(replaying, { type: 'FiltersCleared' })

    // ✅ Then the replay filter stays
    expect(toggled).toBe(replaying)
    expect(cleared).toBe(replaying)
  })

  it('leaves the replay without restoring when the user navigates back', () => {
    // 📦 Given a running replay
    const [model] = init('?host=a.example')
    const [replaying] = update(model, { type: 'ReplayRequested', session: makeSession() })

    // ⚡ When the browser goes back
    const [next] = update(replaying, { type: 'UrlChanged', search: '?host=a.example' })

    // ✅ Then the replay is over and the URL filters apply
    expect(next.replay).toBeNull()
    expect(next.filters).toEqual(model.filters)
  })

  it.each(['', '?'])('reads %j as no filters, and writes no filters as an empty query', (search) => {
    // 📦 Given an empty query

    // ⚡ When it is read and written
    const filters = filtersFromSearch(search)
    const written = searchFromFilters(filters)

    // ✅ Then both are empty
    expect(filters).toEqual(emptyFilters)
    expect(written).toBe('')
  })
})
