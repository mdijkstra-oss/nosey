# Extension architecture

## Platform facts

Sources: https://dev.webfu.se/extension-structure/, /extension-api/, /extension-messaging/, /extension-guide/.

- Manifest V3 only.
- Content scripts "always run inside the Webfuse sandbox". The `world` field is not supported.
- `run_at` is not supported: "Scripts run after the document loads".
- One content script instance runs per tab, and one per iframe when `all_frames` is set. The default is `false`.
- The background is "a persistent service worker". The extension scope persists across navigations within a session.
- `runtime.sendMessage` from the content script to the background is supported.
- The docs say the API is the `browser` namespace, with `chrome` as an alias (https://dev.webfu.se/extension-api/). They do not say if `browser` is a property of `globalThis`. Observed in a real session on 2026-12-04: in the content script it is not, so `globalThis.browser` is undefined. The code reads the bare names `browser`, then `chrome`.
- Observed on 2026-12-04: `location.href` gives the original URL, not the proxied URL.
- "Content scripts are injected into a page as it is served" (https://dev.webfu.se/extension-structure/). The docs do not say what happens on `history.pushState` or on a restore from the back/forward cache.
- Webfuse has no built-in click, input or submit events for extensions.
- `storage.session` "lasts for the duration of the session and is cleared when the session ends" (https://dev.webfu.se/extension-api/). So nothing the extension keeps outlives the session.
- `browser.webfuseSession.log(entry)` writes a plain JSON object to the session audit log (https://dev.webfu.se/session-api/). Observed on 2026-12-04: a call from the background works.
- "When you have not customized the DOMAIN NAME of the Space or are on the FREE plan than whenever your Extension loads a content script it will require permission from the user to load the script." If the user declines, nothing is captured.

## Components

The content script sends each key event to the background, which writes it to the audit log. The extension calls no backend, so it needs no `host_permissions` and no `env` value.

## Capture

- A form that a script sends without a `submit` event (for example a `fetch` on a button click) is not captured as `form_submitted`. This is a known limit.

## Navigation

The content script is the only source of `navigation` events. The background only records them.

- A change of the fragment only is not a navigation. Hash-routed apps (`/#/cart`) are not captured.
- Each page load starts a new content script with no last URL (Platform facts). So a reload of the same URL sends one new `navigation`. A reload is a real page load, so the event is correct.
- Each tab has its own content script and its own last URL, so the background needs no tab id.

## Key events

The backend redacts URLs and decides which URLs are sensitive.
## Record

- The background calls `log()` with the key event plus `session_id`. Webfuse sends the entry to the backend as `client_log_added` and keeps retrying it after the session ended (`BACKEND.md`, Events from the audit log). So the extension keeps no queue and does not retry.
- Webfuse adds no session id to the webhook, so the entry carries it.
- When `log()` throws (for example when the Audit Log App is off), the background logs a warning and drops the event.
- The background writes one entry at a time, in capture order.

## Overlay

- Overlay counts and the last URL reset on each full page load.

## Build

- The zip has `manifest.json` at the root. No hidden files, and each file is under 10 MB (upload rules in the Webfuse extension guide).

## Deploy

Source: https://dev.webfu.se/extension-guide/ (section 7) and the REST API schema at https://webfuse.com/api/schema/.

The deploy script creates the extension on the first run and updates it after that.

- `WEBFUSE_API_BASE` is `https://surfly.online`, the host of the Space. A REST key from this Space returns `401 Invalid key` on `https://webfuse.com` (tested 2026-12-03).
- The deploy does not refresh running sessions. A refresh reloads the user's open pages ("anything the participants had typed into them is lost") and would write extra `navigation` events. New sessions load the new version.

## Code structure

- Code calls the browser globals (`setTimeout`, `requestAnimationFrame`, `Date`) directly. Tests replace them with Vitest fake timers and `vi.stubGlobal`. There is no timer or clock wrapper.
- Features take the Webfuse API parts they need as arguments (for example `log`), so tests pass a fake.
