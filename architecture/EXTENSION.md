# Extension architecture

The extension runs inside every Webfuse session of the Space. It captures activity in the proxied page, shows it live in the page, and forwards key events to the backend.

## Platform facts

Sources: https://dev.webfu.se/extension-structure/, /extension-api/, /extension-messaging/, /extension-guide/.

- Manifest V3 only.
- Content scripts "always run inside the Webfuse sandbox". The `world` field is not supported.
- `run_at` is not supported: "Scripts run after the document loads".
- One content script instance runs per tab, and one per iframe when `all_frames` is set. The default is `false`.
- The background is "a persistent service worker". The extension scope persists across navigations within a session.
- `host_permissions` updates CSP `connect-src` for the extensions origin (popup, background, side panel). "Content scripts are not affected by `host_permissions` — they follow the page's own security context."
- The background runs on "a dedicated extensions origin (`extensions.<your-domain>`)". The exact origin is not documented (see `BACKEND.md`, CORS).
- `runtime.sendMessage` from the content script to the background is supported.
- The docs say the API is the `browser` namespace, with `chrome` as an alias (https://dev.webfu.se/extension-api/). They do not say if `browser` is a property of `globalThis`. Observed in a real session on 2026-12-04: in the content script it is not, so `globalThis.browser` is undefined. The code reads the bare names `browser`, then `chrome`.
- Observed on 2026-12-04: the background runs on the origin `https://extensions.surfly.online`, and `location.href` and `tabs.onUpdated` give the original URLs, not the proxied URLs.
- `tabs.onUpdated` "fires when a tab navigates. Only URL changes are reported": `(tabId, { url }, tab)`. The docs do not say if it fires on `history.pushState`.
- Webfuse has no built-in click, input or submit events for extensions.
- `browser.storage` is available in all components. `storage.session` is per session and per user, and is cleared when the session ends.
- "When you have not customized the DOMAIN NAME of the Space or are on the FREE plan than whenever your Extension loads a content script it will require permission from the user to load the script." If the user declines, nothing is captured.

## Components

| Component | Runs in | Job |
|---|---|---|
| `content.js` | the proxied page | capture, normalize, local model, overlay, classify, URL change candidates |
| `background.js` | the extensions origin | URL change detector, forward key events to the backend |

All calls to the backend go through the background. The content script follows the page's security context, so the page's CSP can block a `fetch` to our backend. The Webfuse messaging guide also routes requests through the background.

## Pipeline

```
content.js                                                     background.js
DOM listeners → normalize → model ──→ overlay
                              └──→ classify ── form_submitted ──→ forward → fetch(backend)
URL sources ───────────── url candidate ──────→ change detector ──┘
                                     tabs.onUpdated ──┘
```

1. **Capture.** One listener per event type on `document`, in the capture phase, passive. The target is `e.composedPath()[0]`.
2. **Normalize.** A pure function turns a DOM event into an `ActivityEvent`.
3. **Model.** An Elm-style `update(model, msg)` keeps the last event and the counters.
4. **Overlay.** Renders the model.
5. **Classify.** A pure function `ActivityEvent → KeyEvent | null`. It decides which form events go to the backend.
6. **Change detector.** Turns URL candidates into `navigation` key events (see below).
7. **Forward.** The background sends each key event to the backend.

## Capture

| Source | Event |
|---|---|
| `click` on `document` | `click` |
| `input` on `document`, debounced per field | `input` |
| `change` on `document` | `change` |
| `submit` on `document` | `submit` |
| `focusin` on `document` | `focus` |

- Listeners ignore events whose `composedPath()` contains the overlay host.
- A form that a script sends without a `submit` event (for example a `fetch` on a button click) is not captured as `form_submitted`. This is a known limit.

## URL change detector

Single-page apps change the URL with `history.pushState` and `history.replaceState`, and these fire no event. So no single browser event finds every navigation. The detector takes URL candidates from many sources and decides in one place.

- **Candidates.** A candidate is `{ tabKey, url, at }`. Any source can send one. A source does not decide if the URL changed.
- **Same URL, other key.** `tabs.onUpdated` can report a page under the tab id before the first content message switches all sources to the single key. So the detector drops a URL that was emitted under another key in the last 2 s (seen in a real session on 2026-12-04).
- **Tab key.** From `tabs.onUpdated`, it is `tabId`. From the content script, the background uses the message sender's tab id. The Webfuse docs do not say if `sender.tab` is set. If it is not, the background uses one key for all tabs. A Solo Space session usually has one tab, so this is acceptable.
- **Decision.** The detector keeps the last URL per tab. It emits a `navigation` key event only when the candidate URL differs from that URL. A repeat from a second source is dropped. The fragment is ignored in the compare.
- **Location.** The detector runs in the background, so all sources meet in one place and a full page load does not reset it.

| Source | Where |
|---|---|
| content script start (full page load) | content |
| `popstate`, `hashchange` | content |
| a check after each `click` and `submit` (after 0 ms and after 300 ms) | content |
| an interval check of `location.href`, every 500 ms, only while the tab is visible | content |
| `tabs.onUpdated` | background |

A new source is one more function that sends candidates. The detector does not change.

## Key events

`KeyEvent` is the ingest body in `BACKEND.md` (Ingest body). The type comes from `@nosey/api` (`ARCHITECTURE.md`, Wire contract). The extension does not check it. The backend refuses a bad body with a `4xx`, and the forwarder drops it.

| Key event | Made by | From |
|---|---|---|
| `form_submitted` | classify (content) | `kind === 'submit'`. `form` holds id, name, action, method and the number of fields. Never field values. |
| `navigation` | change detector (background) | a URL candidate with a new URL |

`id` is `crypto.randomUUID()` and `at` is the time of the first candidate or the DOM event. The extension sends the full URL. The backend redacts it and decides which URLs are sensitive.

## Event shape (local)

```ts
type ActivityEvent = {
  id: string
  kind: 'click' | 'input' | 'change' | 'submit' | 'focus' | 'navigation'
  at: string
  url: string
  target?: { tag: string; id?: string; name?: string; type?: string; role?: string; label?: string }
}
```

`ActivityEvent` stays inside the extension. It feeds the overlay.

## Forward

- The background reads `sessionId` once from `browser.webfuseSession.getSessionInfo()`.
- It sends each key event with `POST {backendUrl}/v1/events` and `X-Session-Id`.
- The background sends one event at a time from one queue. A retry holds back the events behind it.
- A retry waits with backoff: 1 s, doubling, at most 30 s.
- The background handles each response as follows:

| Response | Action |
|---|---|
| `2xx` | Remove the event from the queue. |
| `401` (session not yet known) | Retry, for at most 4 minutes after the first attempt of the event. Then drop and log the event. 4 minutes is below the 5-minute `occurred_at` skew limit of the backend (`BACKEND.md`). |
| `429` | Retry, with no time limit. |
| `5xx` | Retry, with no time limit. |
| Network error | Retry, with no time limit. |
| Any other `4xx` (for example `422` for a validation error, `413`) | Drop and log the event. The body is wrong, so a retry cannot fix it. |

- The 4-minute limit starts again for an event that a new service worker restores, because the queue does not store the time of the first attempt.
- The queue holds at most 500 events. When it is full, the oldest event is dropped.
- The queue is copied to `storage.session`, so a restart of the service worker does not lose it.
- Events stay in order per tab.

## Overlay

- A host element on `document.documentElement` with `attachShadow({ mode: 'closed' })`. Page CSS cannot reach the overlay, and overlay CSS cannot leak into the page.
- `position: fixed`, maximum `z-index`, `pointer-events: none`. The overlay never blocks the page.
- It shows the last event and a small counter per kind.
- It renders at most once per animation frame (`requestAnimationFrame`), not once per event.

## State across page loads

Each full navigation starts a new content script, so its model resets. State for the whole session (detector, queue) lives in the background, with the queue copied to `storage.session`.

## Configuration

Webfuse configures extensions through the manifest `env` key, an array of `{ key, value, description }`. Code reads the values as `browser.webfuseSession.env.<key>`. Webfuse does not support options pages or `storage.managed`.

`scripts/build.ts` generates `build/manifest.json` from `BACKEND_PUBLIC_URL`. Locally, Node reads it from `extension/.env` (`node --env-file-if-exists`). In CI, it comes from the GitHub Environment:

```json
{
  "manifest_version": 3,
  "name": "nosey",
  "version": "<package version>",
  "background": { "service_worker": "background.js" },
  "content_scripts": [{ "matches": ["<all_urls>"], "js": ["content.js"], "all_frames": false }],
  "host_permissions": ["https://nosey-api.mdijkstra.dev/*"],
  "env": [{ "key": "backendUrl", "value": "https://nosey-api.mdijkstra.dev", "description": "nosey backend base URL" }]
}
```

- One value sets both `env` and `host_permissions`, so the two always match. A match pattern needs a path, so the build appends `/*`.

## Build

- esbuild bundles `src/content.ts` and `src/background.ts` into `build/content.js` and `build/background.js`. Format: IIFE, one file each, no ES modules, no code splitting.
- The zip has `manifest.json` at the root. No hidden files, and each file is under 10 MB (upload rules in the Webfuse extension guide).
- `src/content.ts` and `src/background.ts` are the composition roots. They may import features. Features do not import each other.

## Deploy

Source: https://dev.webfu.se/extension-guide/ (section 7) and the REST API schema at https://webfuse.com/api/schema/.

`scripts/deploy.sh`, the same script locally and in CI:

1. Build and zip.
2. Find the storage app: `GET {WEBFUSE_API_BASE}/api/spaces/{space_id}/storages/` with `Authorization: Token <WEBFUSE_SPACE_KEY>`. Use the one result ("Default Storage"). If there is not exactly one, stop with an error.
3. Find the extension: if `WEBFUSE_EXTENSION_ID` is set, use it. Else `GET …/extensions/` and look for the name `nosey`.
4. If no extension exists, `POST …/extensions/` as `multipart/form-data` with `zip_file` and `storage_app`. Print the new id, so it can be stored as `WEBFUSE_EXTENSION_ID`.
5. Else `PUT …/extensions/{extension_id}/` with the same fields.

- `WEBFUSE_API_BASE` is `https://surfly.online`, the host of the Space. A REST key from this Space returns `401 Invalid key` on `https://webfuse.com` (tested 2026-12-03).
- A `PUT` resets `env` to the manifest values, so the repository config always wins over edits in Studio.
- The deploy does not refresh running sessions. A refresh reloads the user's open pages ("anything the participants had typed into them is lost") and would write extra `navigation` events. New sessions load the new version. After a deploy, start a new session.

## Code structure

```
extension/
  scripts/
    build.ts        bundle, generate manifest, zip
    deploy.sh       upload to Webfuse
  src/
    content.ts      composition root (content)
    background.ts   composition root (background)
    features/
      capture/      DOM listeners, normalize, URL candidate sources
      activity/     model, msg, update, store, overlay view
      classify/     ActivityEvent → form_submitted
      navigation/   URL change detector (background)
      forward/      queue, retry, backend client (background)
    shared/
      activity.ts   ActivityEvent type
      browser.ts    Webfuse API type, scoped global lookup, session id, env
      messages.ts   content-to-background message types and their shape check
      url.ts        URL without its fragment, http and https check
```

- `shared/` holds one file per concern. A concern gets a folder only when it has more than one file.
- Code calls the browser globals (`setTimeout`, `setInterval`, `requestAnimationFrame`, `fetch`, `Date`) directly. Tests replace them with Vitest fake timers (`vi.useFakeTimers`) and `vi.stubGlobal`. There is no timer or clock wrapper.
- Features take the Webfuse API parts they need as arguments (for example `storage.session`), so tests pass a fake.

The vertical-slice, Elm-style and test rules in `ARCHITECTURE.md` and `../AGENTS.md` apply.
