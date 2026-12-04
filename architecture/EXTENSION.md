# Extension architecture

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
- Observed on 2026-12-04: the background runs on the origin `https://extensions.surfly.online`, and `location.href` gives the original URL, not the proxied URL.
- "Content scripts are injected into a page as it is served" (https://dev.webfu.se/extension-structure/). The docs do not say what happens on `history.pushState` or on a restore from the back/forward cache.
- Webfuse has no built-in click, input or submit events for extensions.
- `browser.storage` is available in all components. `storage.session` is per session and per user, and is cleared when the session ends.
- "When you have not customized the DOMAIN NAME of the Space or are on the FREE plan than whenever your Extension loads a content script it will require permission from the user to load the script." If the user declines, nothing is captured.

## Components

All calls to the backend go through the background. The content script follows the page's security context, so the page's CSP can block a `fetch` to our backend. The Webfuse messaging guide also routes requests through the background.

## Capture

- A form that a script sends without a `submit` event (for example a `fetch` on a button click) is not captured as `form_submitted`. This is a known limit.

## Navigation

The content script is the only source of `navigation` events. The background only forwards them.

- A change of the fragment only is not a navigation. Hash-routed apps (`/#/cart`) are not captured.
- Each page load starts a new content script with no last URL (Platform facts). So a reload of the same URL sends one new `navigation`. A reload is a real page load, so the event is correct.
- Each tab has its own content script and its own last URL, so the background needs no tab id.

## Key events

The backend redacts URLs and decides which URLs are sensitive.
## Forward

- The background sends one event at a time from one queue. This keeps the events of each tab in order. A retry holds back the events behind it.

| Response | Action |
|---|---|
| `401` (session not yet known) | Retry until 24 hours after the event's `at`, then drop. A started webhook that failed during a backend outage can come again hours later (https://dev.webfu.se/webhooks/). The backend takes events until 24 hours after the session start (`BACKEND.md`). |
| `429`, `5xx`, network error | Retry, with no time limit. |
| Any other `4xx` | Drop and log. The body is wrong, so a retry cannot fix it. |

- The queue is copied to `storage.session`, so a restart of the service worker does not lose it. The 24-hour limit counts from `at`, so a restart does not reset it.
- Each POST carries `X-Sent-At`, the clock at the send. The backend uses it to place the event in time (`BACKEND.md`, Event time).

## Overlay

- Overlay counts and the last URL reset on each full page load. Only the forward queue lives for the whole session.

## Configuration

Webfuse configures extensions through the manifest `env` key, an array of `{ key, value, description }`. Code reads the values as `browser.webfuseSession.env.<key>`. Webfuse does not support options pages or `storage.managed`.

## Build

- The zip has `manifest.json` at the root. No hidden files, and each file is under 10 MB (upload rules in the Webfuse extension guide).

## Deploy

Source: https://dev.webfu.se/extension-guide/ (section 7) and the REST API schema at https://webfuse.com/api/schema/.

The deploy script creates the extension on the first run and updates it after that.

- `WEBFUSE_API_BASE` is `https://surfly.online`, the host of the Space. A REST key from this Space returns `401 Invalid key` on `https://webfuse.com` (tested 2026-12-03).
- A `PUT` resets `env` to the manifest values, so the repository config always wins over edits in Studio.
- The deploy does not refresh running sessions. A refresh reloads the user's open pages ("anything the participants had typed into them is lost") and would write extra `navigation` events. New sessions load the new version.

## Code structure

- Code calls the browser globals (`setTimeout`, `requestAnimationFrame`, `fetch`, `Date`) directly. Tests replace them with Vitest fake timers and `vi.stubGlobal`. There is no timer or clock wrapper.
- Features take the Webfuse API parts they need as arguments (for example `storage.session`), so tests pass a fake.
