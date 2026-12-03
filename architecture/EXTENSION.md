# Extension architecture

The extension runs inside every Webfuse session of the Space. It captures activity in the proxied page, shows it live in the page, and forwards key events to the backend.

## Platform facts

Source: https://dev.webfu.se (`/extension-structure/`, `/extension-api/`, `/extension-messaging/`, `/session-events/`).

- Manifest V3 only.
- Content scripts "always run inside the Webfuse sandbox". The `world` field is not supported.
- `run_at` is not supported: "Scripts run after the document loads".
- One content script instance runs per tab, and one per iframe when `all_frames` is set. The default is `false`.
- The background is "a persistent service worker". The extension scope persists across navigations within a session.
- `host_permissions` widens CSP `connect-src` for the popup, background and side panel. It "does not affect content scripts — they run in the page's security context."
- The backend must send CORS headers for calls from the background.
- `runtime.sendMessage` from the content script to the background is supported.
- `tabs.onUpdated` reports URL changes only: `(tabId, { url }, tab)`.
- Webfuse has no built-in click, input or submit events for extensions.
- `browser.storage` is available in all components. `storage.session` is per session and per user, and is cleared when the session ends.

## Components

| Component | Runs in | Job |
|---|---|---|
| `content.js` | the proxied page | capture, normalize, local model, overlay, classify |
| `background.js` | the extension origin | forward key events to the backend |

All calls to the backend go through the background. A `fetch` from the content script falls under the CSP of each proxied site, so it is not reliable.

## Pipeline

```
content.js                                                  background.js
DOM listeners → normalize → model ──→ overlay
                              └──→ classify → runtime.sendMessage ──→ client → fetch(backend)
```

1. **Capture.** One listener per event type on `document`, in the capture phase, passive. The target is `e.composedPath()[0]`.
2. **Normalize.** A pure function turns a DOM event into an `ActivityEvent`.
3. **Model.** An Elm-style `update(model, msg)` keeps the last event and the counters.
4. **Overlay.** Renders the model.
5. **Classify.** A pure function `ActivityEvent → KeyEvent | null`. It decides what goes to the backend.
6. **Forward.** The content script sends each key event to the background. The background sends it to the backend.

## Capture

| Source | Event |
|---|---|
| `click` on `document` | `click` |
| `input` on `document`, debounced per field | `input` |
| `change` on `document` | `change` |
| `submit` on `document` | `submit` |
| `focusin` on `document` | `focus` |
| Content script start (full page load) | `navigation` |
| `popstate`, `hashchange` | `navigation` |

- The extension never captures input values. Fields can hold passwords and card numbers. It records that an input happened, with the field name and type.
- Listeners ignore events whose `composedPath()` contains the overlay host.
- `history.pushState` and `history.replaceState` fire no event.

## Event shape

```ts
type ActivityEvent = {
  id: string            // crypto.randomUUID()
  kind: 'click' | 'input' | 'change' | 'submit' | 'focus' | 'navigation'
  at: string            // wall clock, ISO 8601
  url: string
  target?: { tag: string; id?: string; name?: string; type?: string; role?: string; label?: string }
}
```

## Classify

| Condition | Key event |
|---|---|
| `kind === 'submit'` | `form_submitted` |
| `kind === 'navigation'` and the URL path matches a sensitive pattern (`/checkout`, `/billing`, `/settings`) | `sensitive_url_visited` |
| anything else | none |

Further detection rules plug into the same function.

## Overlay

- A host element on `document.documentElement` with `attachShadow({ mode: 'closed' })`. Page CSS cannot reach the overlay, and overlay CSS cannot leak into the page.
- `position: fixed`, maximum `z-index`, `pointer-events: none`. The overlay never blocks the page.
- It shows the last event.
- It renders at most once per animation frame (`requestAnimationFrame`), not once per event.

## State across page loads

Each full navigation starts a new content script, so its model resets. State for the whole session lives in the background or in `storage.session`.

## Configuration

Webfuse configures extensions through the manifest `env` key. Code reads the values as `browser.webfuseSession.env.<key>` in all components. Webfuse does not support options pages or `storage.managed`.

- A build step generates `manifest.json` from one config: `extension/.env` locally, the GitHub Environment in CI.
- `BACKEND_PUBLIC_URL` sets both `env.backendUrl` and `host_permissions`. `host_permissions` is static and controls CSP, so it must match the URL. One source keeps the two in sync.
- Deploy uploads the zip with `PUT /api/spaces/{space_id}/extensions/{extension_id}/`. A `PUT` resets `env` to the manifest values, so the repository config always wins over edits in Studio.
- `GET /api/spaces/{space_id}/sessions/{session_id}/refresh-extension/{extension_id}/` loads the new version into running sessions.
- The same deploy script runs locally and in CI. Only the source of the values differs.

## Code structure

```
extension/
  manifest.json
  src/
    features/
      capture/      listeners, normalize
      activity/     model, msg, update, overlay view
      classify/     ActivityEvent → KeyEvent
      forward/      background client
    shared/
```

The vertical-slice, Elm-style and test rules in `ARCHITECTURE.md` and `../AGENTS.md` apply.
