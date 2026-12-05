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
- "When you have not customized the DOMAIN NAME of the Space or are on the FREE plan than whenever your Extension loads a content script it will require permission from the user to load the script." If the user declines, the extension captures nothing.

## Components

The content script sends each key event to the background, which writes it to the audit log. The popup shows the activity (Activity popup). The extension calls no backend, so it needs no `host_permissions` and no `env` value.

## Capture

`form_submitted` means that the browser fired a `submit` event and the event reached the document. There is no `formdata` listener, and the extension does not check what the page does with the submit. Known limits:

- A submit that the page cancels (`preventDefault()`) still sends an event.
- A form that the page sends without a `submit` event gives no event: `form.submit()`, or a script that sends the fields with `fetch` on a button click.
- A form in a shadow root sends none. The `submit` event is not composed, so it does not leave the shadow root (https://html.spec.whatwg.org/multipage/form-control-infrastructure.html#form-submission-algorithm).
- A form in an iframe sends none, because the content script runs in the top frame only (`all_frames` is `false`).
- The capture ignores an event with `isTrusted` false. A page script can dispatch a `submit` or a `click` of its own, and the audit log must hold user actions only. Observed on 2026-12-05 in a session: user clicks, key presses and a form submit are trusted in the proxied page, and 9 `change` events that the GitHub login page made at load are not. The Webfuse docs do not state this.

## Navigation

The content script is the only source of `navigation` events. The background only records them.

- Where the browser has the Navigation API (`window.navigation`), the content script listens to `currententrychange`. It fires after each same-document change of the URL, also for `history.pushState` and `replaceState`. No poll runs then. The `navigate` event is not used: it fires before the URL changes, and the page can still cancel it (https://developer.chrome.com/docs/web-platform/navigation-api).
- 91.58% of browser use has the API (https://caniuse.com/mdn-api_navigation, StatCounter data of November 2026). Firefox has it from 147 and Safari from 26.2.
- Without the API, `pushState` and `replaceState` fire no event. The content script then checks the URL on `popstate` and every 500 ms while the page is visible. Known limit of the poll: two route changes in one interval give one event.
- A page from the back/forward cache runs no script again. So the content script also sends a navigation on `pageshow` when `persisted` is true (https://web.dev/articles/bfcache).
- Not tested in a real Webfuse session: that one route change in a single-page app gives one event.
- A change of the fragment only is not a navigation. Hash-routed apps (`/#/cart`) are not captured.
- Each page load starts a new content script with no last URL (Platform facts). So a reload of the same URL sends one new `navigation`. A reload is a real page load, so the event is correct.
- Each tab has its own content script and its own last URL, so the background needs no tab id.

## Key events

- Only the origin and the path of an address leave the page, with `:id` for each id-like segment. This applies to the page URL and to a form `action`. The rule, its reason and its known limit are in `ARCHITECTURE.md` (Security).
- The compare for a navigation uses the full URL, which stays in the page. So a change of the query string only, or from `/user/1` to `/user/2`, sends a navigation with the same address as the one before.
- An address over 2048 characters is cut to 2048. The backend refuses a longer one, and the event would be lost.
- The backend decides which paths are sensitive (`ARCHITECTURE.md`, Events).

## Record

- The background calls `log()` with the key event plus `session_id`. Webfuse sends the entry to the backend as `client_log_added` and keeps retrying it after the session ended (`BACKEND.md`, Events from the audit log). So the extension keeps no queue and does not retry.
- Webfuse adds no session id to the webhook, so the entry carries it.
- When `log()` throws (for example when the Audit Log App is off), the background logs a warning and drops the event.
- The background writes one entry at a time, in capture order.

## Activity popup

The live view of the captured activity is the popup of the extension (`action.default_popup`), not an element in the page.

- The content script captures and holds nothing, because it lives for one page load. The background holds the count per kind and the last event of the session. The popup shows them.
- Why the background holds the state: "For persistent state, it is recommended to use the Background Component, as the lifetime of the Popup is not guaranteed across open and closed states." (https://dev.webfu.se/extension-structure/, Popup Component)
- Why the popup, not an element in the page: the popup is a frame of the session UI, next to the page frame. So a page load does not rebuild it. Also, the extension adds no element to a page that it does not own.
- A popup that opens asks the background for the state. After that, the background sends the state after each event. The reply of `runtime.sendMessage` is "the first listener's response" (https://dev.webfu.se/extension-messaging/).
- The background opens the popup at start with `browserAction.openPopup(true)`: "clicking outside the popup will not close it". `browserAction.setPopupPosition` puts it in the lower right corner (https://dev.webfu.se/extension-api/).
- Seen in a real session on 2026-12-05: the popup opens with the session, with no click. It stays open over a new tab and over a form submit that loads a new page. The counts continue. With `openPopup()` without `true`, it closed when the user opened a new tab.
- The popup state is only for display. The record is the audit log, and each key event goes there at once. The background "runs on every participant's side" (https://dev.webfu.se/extension-structure/), so each participant sees their own activity.
- The docs do not say how long the background lives. If it restarts in a session, the counts start at 0 again. `storage.session` is the documented alternative that would survive that. It is not used: it would cost one write for each click and key press, for a display.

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
