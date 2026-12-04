# Web architecture

The dashboard is one page. The visual reference is the Datadog Log Explorer: dense rows, a facet sidebar with counts, monospace timestamps.

## Authentication

The client has no login code. The gateway asks for basic auth before a request reaches the web files or the backend (`GATEWAY.md`, Login). The browser then sends the header on each `/v1` call.

## Hosting

- The bucket and the gateway routes are in `INFRA.md` (Web bucket) and `GATEWAY.md` (Routes and Security headers).
- The website endpoint is public. Anyone who knows its URL can read the built files without the login. The files hold no secret and no data. All data comes from `/v1`, behind the login.
- The built app has no inline script and no inline style element, so the gateway CSP can stay at `'self'`. Vue sets `:style` bindings through the CSSOM, which `style-src 'self'` allows.

## Data flow

- The stream opens with `after=<head_cursor>` from the first events page, so no event falls between the page and the stream.
- A streamed row is skipped when the list holds its `id`, or when its `seq` is below `next_cursor`: a later page holds it. The stream resends up to 200 `seq` values (`BACKEND.md`, Live updates).
- The facet counts refresh at most once every 2 seconds while events arrive.
- A filter change closes the stream and starts again from the first events page, so the page and the stream always use the same filters.
- Accepted risk: after an error answer on the stream request, the browser does not reconnect. The stream then stays offline until the user clicks Reconnect. There is no automatic retry.

## Replay

The brief asks for a player, not a static list: play, pause, scrub, in the original order and at the original pace.

1. The playhead moves on a millisecond clock (`requestAnimationFrame`), also through gaps with no events. A jump from event to event would lose the pace.
2. Replay loads all events of the session before it plays. It follows `next_cursor` until it is `null`, because the track needs the last event time. Then it sorts them by the browser time `at`, which also gives the pace (`BACKEND.md`, Events from the audit log).
3. The timeline runs from the earlier of `started_at` and the first event to the later of `ended_at` and the last event. So an event with a skewed clock is still on the track.
4. A live session has no replay, because it still gets events. A stale session has one (`BACKEND.md`, `GET /v1/sessions`).
5. The page URL holds `replay=<session id>`, so a reload or a shared link opens the player. The URL holds only the id, so the page loads that session first. A replay from a link has no view from before it, so its exit goes to the full log.

## Code structure

- The page (`src/app/`) owns the filters. It passes them to each slice as props and receives messages back, because a feature cannot import another feature (`../AGENTS.md`, Frontend structure).
- The API client is in `shared/api`, because more than one slice reads events.

## Slice state

A slice uses the simplest form that holds its state.

- **Plain composable** (`facets`, `sessions`). The state is refs. There is no message type.
- **Elm-style store** (`app`, `events`, `replay`). Use it only when the state has real transitions: a message has a different result in a different state, for example a replay phase or a stream generation. It has `model.ts`, `msg.ts` and a pure `update.ts`: `(model, msg) => [model, effects]`. The composable runs the effects.
- Pure logic outside `update.ts` goes in its own file with its own test.

## Libraries

Each concern has one library. Logic that no library has stays in the slices.

| Concern | Library | Note |
|---|---|---|
| HTTP | [ky](https://github.com/sindresorhus/ky) | |
| API calls | [openapi-fetch](https://openapi-ts.dev/openapi-fetch/) | It does not check the response: the backend is the trust boundary. |
| Browser APIs | [VueUse](https://vueuse.org) | |
| Dates, durations, numbers | `Intl` | |

Two VueUse functions are not used:

- `useEventSource` sets its status to `CLOSED` on every error, also while the browser reconnects. The stream badge needs "reconnecting" and "offline" as two states. It also gives only the last message as a ref, not one callback per message. `shared/api/stream.ts` wraps `EventSource` instead. It does not check the shape of the stream data at run time, for the same reason as openapi-fetch: the dashboard reads its own backend.
- `useUrlSearchParams` cannot tell a back or forward step from a write of its own. Only back and forward must make the page read the URL again. The page writes the URL with `history.pushState` and listens for `popstate`.

`Intl.DurationFormat` needs Chrome 129, Firefox 136 or Safari 16.4 or newer.

## Errors

The backend sends errors as RFC 9457 problem details. The client accepts problem members it does not know, because RFC 9457 lets a server add members.
