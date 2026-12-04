# Web architecture

The dashboard is one page. It lists sessions and their events like a log viewer, and it replays ended sessions. The visual reference is the Datadog Log Explorer: dense rows, a facet sidebar with counts, monospace timestamps.

Vue 3, TypeScript, Vite. Node is the current LTS, and pnpm is pinned with `packageManager` in the root `package.json`. The cross-part rules (vertical slices, Elm-style components, wire contract, tests) are in `ARCHITECTURE.md` and `../AGENTS.md`.

## Authentication

- Every request except `/healthz` needs basic auth, the static files included. Caddy asks the backend with `forward_auth` to `GET /v1/auth`, so the credentials live in the backend only (see `BACKEND.md`, Dashboard authentication).
- The first request gets `401` with `WWW-Authenticate: Basic`, so the browser asks for the password before it shows the page. After that, it sends the `Authorization` header on every same-origin request, the SSE stream included.

## Container

- One Serverless Container, port 8080. Image: `caddy:2.11-alpine` or newer, with the built files in `/srv`.
- Caddy forwards `/v1/*` to `BACKEND_PUBLIC_URL`, with the `Authorization` header unchanged. The dashboard therefore calls its own origin. It needs no CORS, and `EventSource` sends the basic auth credentials.
- Caddy forwards only `GET` and `HEAD` on `/v1/*`. Other methods get `405`. The dashboard only reads, and the extension sends events to the backend directly.
- Caddy flushes `text/event-stream` responses at once, so SSE is not buffered.
- Every response has `Content-Security-Policy` (`'self'` only, `data:` images, no framing), `X-Content-Type-Options: nosniff` and `Referrer-Policy: no-referrer`. The built app has no inline script or inline style element. Vue sets `:style` bindings through the CSSOM, which `style-src 'self'` allows.
- Caddy runs as the user `caddy`, not root. Port 8080 needs no capability.
- Before v2.11, Caddy passes the incoming `Host` header to the upstream. The Scaleway gateway would then not route the request. The Caddyfile sets the upstream host anyway, so it works on any version.

```
{
	auto_https off
	admin off
}

:{$PORT:8080} {
	header {
		Content-Security-Policy "default-src 'self'; connect-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"
		X-Content-Type-Options nosniff
		Referrer-Policy no-referrer
	}
	handle /healthz {
		respond 200
	}
	# The backend holds the dashboard credentials, so Caddy asks it before it serves anything.
	@gated not path /healthz
	forward_auth @gated {$BACKEND_PUBLIC_URL} {
		uri /v1/auth
		header_up Host {upstream_hostport}
	}
	@read_api {
		path /v1/*
		method GET HEAD
	}
	# Ingest goes to the backend directly, not through the dashboard origin.
	handle @read_api {
		reverse_proxy {$BACKEND_PUBLIC_URL} {
			header_up Host {upstream_hostport}
		}
	}
	handle /v1/* {
		header Allow "GET, HEAD"
		respond 405
	}
	handle {
		root * /srv
		try_files {path} /index.html
		file_server
	}
}
```

- Local development: `pnpm --filter web dev`. The Vite dev server forwards `/v1` to `http://localhost:8080`.

## Layout

```
┌──────────────┬──────────────────────────────────────────────┐
│ Sessions     │ [replay timeline, only in replay]            │
│  ● live …    ├──────────────────────────────────────────────┤
│  ○ ended … ▶ │ time         kind  session host  path      ⚠ │
│──────────────│ 12:01:03.210 nav   a1b2    shop  /cart       │
│ Type     (n) │ 12:01:09.880 nav   a1b2    shop  /checkout ⚠ │
│ Domain   (n) │ 12:01:15.020 form  a1b2    shop  /checkout ⚠ │
│ Path     (n) │ …   (scroll down for older pages)             │
│ Sensitive(n) │                                              │
│ Session  (n) │                                              │
└──────────────┴──────────────────────────────────────────────┘
```

- **Sessions panel.** Live sessions first, with a live marker. Ended sessions have a replay button. The list updates from the SSE `session` messages.
- **Facet sidebar.** One checkbox group per facet, with counts from `GET /v1/events/facets`.
- **Log list.** Newest `seq` first (insert order, `BACKEND.md`, Query rules). New events arrive over SSE at the top. Older pages load on scroll.
- The filters are in the URL query, so a reload or a shared link shows the same view.

## Data flow

1. Load `GET /v1/sessions`, `GET /v1/events` and `GET /v1/events/facets` with the current filters.
2. Open `GET /v1/events/stream` with the same filters and `after=<head_cursor>` from the events page.
3. On each `audit_event`, add the row at the top. Skip a row the list holds (same `id`), and a row with a `seq` below `next_cursor`: a later page holds it. Refresh the facet counts at most once every 2 seconds.
4. On each `session` message, update or add the session in the panel.
5. When the filters change, close the stream and start again at step 1.
6. When `EventSource` reconnects, load `GET /v1/sessions` again.

## Replay

The brief asks for a player, not a static list: play, pause, scrub, in the original order and at the original pace.

1. The user clicks the replay button of an ended session.
2. The page saves the current filters, sets the filter to that session, and loads all its events with `GET /v1/events?session_id=…&order=asc&limit=500`. It follows `next_cursor` until it is `null`.
3. A timeline appears above the log list. It runs from the earlier of `started_at` and the first event to the later of `ended_at` and the last event. An event with a skewed clock is therefore still on the track.
4. Each event is a marker on the track. Where markers are too close to tell apart, one marker shows the count.
5. The playhead moves continuously from a clock in milliseconds (`requestAnimationFrame`). It also moves through gaps with no events.
6. The last event at or before the playhead gets the highlight and an arrow. The list scrolls to keep it in view.
7. Controls: play, pause, speed (1×, 2×, 4×, 8×), and drag the playhead to any time.

Leaving replay restores the saved filters.

## Code structure

```
web/
  Caddyfile
  Dockerfile
  src/
    app/            composition root: the page, owns the filter state and the URL sync
    features/
      sessions/     sessions panel
      facets/       facet sidebar
      events/       log list, SSE stream, older pages
      replay/       timeline, clock, highlight
    shared/
      api/          ky client, SSE wrapper, Zod schemas for the dashboard API
      elm/          the store that runs update.ts, latestRequest (one request at a time per slice)
      ui/           UI primitives, Intl formats
    testing/        builders for tests. Only *.test.ts files import it (dependency-cruiser rule)
```

- Slices do not import each other. `app/` may import slices. Slices do not import `app/`.
- The page holds the filter state, passes it to each slice as props, and receives messages from them. Example: the replay button sends a message to the page, and the page sets the session filter.
- The dashboard API schemas are in `shared/api`, because more than one slice reads events.

## Libraries

Each concern has one library. The slices keep their own logic in pure `update.ts` files.

| Concern | Library | Use |
|---|---|---|
| HTTP | [ky](https://github.com/sindresorhus/ky) | `GET` calls. `.json(schema)` checks each answer against its Zod schema. `ky.create` sets `retry: { limit: 2 }` and `timeout: 10_000`. ky retries a `GET` 2 times on a network error and on 408, 413, 429, 500, 502, 503 and 504. A request times out after 10 seconds. |
| Wire types | Zod 4 | Schemas in `shared/api/schemas.ts`. Zod runs `jitless`, because the CSP blocks `new Function`. |
| Browser APIs | [VueUse](https://vueuse.org) | `useRafFn` (replay clock), `useElementSize` (timeline width), `useIntersectionObserver` (older pages), `useEventListener` (`popstate`), `useThrottleFn` (facet refresh). |
| Dates, durations and numbers | `Intl.DateTimeFormat`, `Intl.DurationFormat`, `Intl.NumberFormat` | `shared/ui/format.ts`. The wire and the database hold UTC. Times and counts show in the user's timezone and browser locale. The log clock always uses a 24-hour clock with milliseconds. Durations are words, so they use English, the language of the dashboard text. |

Two VueUse functions are not used:

- `useEventSource` sets its status to `CLOSED` on every error, also while the browser reconnects. The stream badge needs "reconnecting" and "offline" as two states. It also gives only the last message as a ref, not one callback per message. `shared/api/stream.ts` wraps `EventSource` instead.
- `useUrlSearchParams` cannot tell a back or forward step from a write of its own. Only back and forward end a replay. The page writes the URL with `history.pushState` and listens for `popstate`.

`Intl.DurationFormat` needs Chrome 129, Firefox 136 or Safari 16.4 or newer.

## Errors

- The backend sends errors as RFC 9457 problem details (`application/problem+json`). A validation error has status `422`.
- `errorMessage` in `shared/api/client.ts` turns a ky error into one line of text: the status, the `detail` and each `errors[]` entry (`location` and `message`). A `401` asks the user to reload the page.
- The problem schema accepts members it does not know, because RFC 9457 lets a server add members. An error body that is not a problem still shows the status.
