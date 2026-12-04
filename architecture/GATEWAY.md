# Gateway architecture

Caddy container in `/gateway`. It is the only public entry. It holds both domains, the routes to the backend and the web bucket, the dashboard login and the dashboard security headers. Cross-part decisions are in `ARCHITECTURE.md`. The Scaleway resources are in `INFRA.md`.

## Why one gateway

- The backend has no public endpoint. Only the private network reaches it.
- The login is in one place. The backend has no auth code. The web bucket holds only the built files.
- The extension and Webfuse keep their URLs: `https://nosey-api.mdijkstra.dev/v1/events` and `https://nosey-api.mdijkstra.dev/webhooks/webfuse`.

## Routes

| Method | Path | Login | Goes to |
|---|---|---|---|
| any | `/healthz` | no | the gateway answers `200` |
| `OPTIONS`, `POST` | `/v1/events` | no | backend. The session id is the check (`BACKEND.md`, Session authentication) |
| `POST` | `/webhooks/webfuse` | no | backend. The HMAC signature is the check (`BACKEND.md`, Signature check) |
| `GET`, `HEAD` | `/v1/*` | yes | backend |
| any other | `/v1/*` | yes | `405` with `Allow: GET, HEAD` |
| any | `/assets/*` | yes | web bucket, same path |
| any | every other path | yes | web bucket, `/index.html` |

- Both hosts serve the same routes. A split per host adds a second route table and protects nothing more, because each route has its own check. So the dashboard also answers on `nosey-api.mdijkstra.dev`, behind the same login.
- The dashboard only reads. Only ingest and the webhook write, and they skip the login.
- The build holds `index.html` and `/assets/` only. So every other path is a page of the app, and the gateway asks the bucket for `/index.html`. A deep link or a reload works, and the bucket never gets a path that is not a file. A missing asset gets the bucket's error answer, not the page. Without an error document, the Scaleway docs do not say what that answer is.
- The gateway answers `/healthz` itself. Each container has its own HTTP health check on `/healthz`. The Scaleway docs say that the HTTP probe calls a path on the container ([glossary](https://github.com/scaleway/docs-content/blob/main/pages/serverless-containers/concepts/glossary.mdx), Health check). They do not say through which endpoint it calls, or if it works with the public endpoint off. Check the container status after the first deploy.

## Login

- Caddy `basic_auth` with bcrypt, realm `nosey`. A failed login gets `401` with `WWW-Authenticate: Basic realm="nosey"`, so the browser asks for the password. After that, the browser sends the `Authorization` header on every same-origin request, the SSE stream included.
- `GATEWAY_BASIC_AUTH_USER` holds the user (`nosey`). `GATEWAY_BASIC_AUTH_HASH` holds the bcrypt hash. OpenTofu takes the hash from `random_password.basic_auth.bcrypt_hash`. The plain password is only an OpenTofu output for the owner (`make get KEY=basic_auth_password`).
- The Caddyfile parser turns on the `basic_auth` hash cache (Caddy source, `modules/caddyhttp/caddyauth/caddyfile.go`). bcrypt therefore runs once per instance for each new login, not on every request.
- The gateway removes the `Authorization` header before it forwards. The upstreams do not need it, and the private endpoint is plain HTTP.

## Forwarding

- The backend upstream is `BACKEND_PRIVATE_URL`, the private endpoint of the backend container. Scaleway documents the format `http://<CONTAINER_ID>.<PRIVATE_NETWORK_ID>.internal` ([use-private-networks](https://github.com/scaleway/docs-content/blob/main/pages/serverless-containers/network-and-security/use-private-networks.mdx)). OpenTofu sets the scheme, because the provider docs do not say if the `private_endpoint` attribute holds it.
- The web upstream is `WEB_BUCKET_URL`, the website endpoint of the web bucket: `https://<bucket>.s3-website.<region>.scw.cloud` ([bucket-website](https://github.com/scaleway/docs-content/blob/main/pages/object-storage/buckets/bucket-website.mdx), Access your website). The gateway reaches it over the internet. A container on a private network still sends internet traffic through its public interface ([containers-private-networks](https://github.com/scaleway/docs-content/blob/main/pages/serverless-containers/network-and-security/containers-private-networks.mdx), Features).
- The `Host` header is the upstream host for both upstreams. The Scaleway docs do not say how the private endpoint routes a request. The upstream host is the value `curl` sends in the documented example. The website endpoint name holds the bucket name, so it needs its own host name too.
- Only the backend gets `X-Nosey-Client-IP`. Neither upstream gets the `Authorization` header.
- Caddy flushes a `text/event-stream` response at once, so SSE is not buffered ([Caddy docs, reverse_proxy](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy#flush_interval)). The Caddyfile does not set `flush_interval`: a negative value keeps the upstream request open after the client leaves.
- `encode` compresses JSON, problem details and the dashboard files with zstd or gzip. Its `match` lists those content types, so `text/event-stream` stays plain: without the list, Caddy compresses the stream too and holds events back (seen in `scripts/test.sh`).
- The container timeout (300 seconds) also cuts SSE streams. The gateway timeout must not be lower than the backend's. Both keep the default (`INFRA.md`).

## Client address

The backend rate limit per client IP must see the real client, also with the gateway in the path.

- Scaleway docs ([request-headers](https://github.com/scaleway/docs-content/blob/main/pages/serverless-containers/network-and-security/request-headers.mdx)): Scaleway sets `X-Real-IP` to the IP of the caller and overwrites a value the client sent. A client can change `X-Forwarded-For`. The docs do not say if Scaleway appends to `X-Forwarded-For`, and they do not list the addresses of the Scaleway proxy.
- The gateway reads the client from `X-Real-IP` (Caddy `client_ip_headers`). Caddy reads that header only from a trusted proxy. The proxy addresses are not documented, so the gateway trusts every peer (`trusted_proxies static 0.0.0.0/0 ::/0`).
- The gateway writes that address to `X-Nosey-Client-IP` and overwrites any value the client sent. The backend keys the limit on this header only (`BACKEND.md`, Limits). The request-headers page lists no use of this name, so the result does not depend on how Scaleway handles `X-Forwarded-For`.
- The backend cannot use `X-Real-IP`: Scaleway sets it to the caller, and the caller of the backend is the gateway.
- The backend access log holds `client_ip`, the key of each request. After a deploy, two calls from different networks must show two different values (`INFRA.md`).

Risk of `trusted_proxies 0.0.0.0/0`: the Scaleway docs do not say that the Scaleway proxy is the only way to reach the gateway. If another way exists, a caller on it can send its own `X-Real-IP` and so choose its rate limit key. It can then avoid the per-IP limit or use up the bucket of another address. The session check, the per-session limit, the signature check and the login do not use this address, so they still hold. On the private network, only nosey resources can reach the gateway.

## Security headers

The gateway sets these headers on every dashboard file. It replaces a value with the same name from the bucket (Caddy `header` with `defer`).

| Header | `/assets/*` | Other paths (`index.html`) |
|---|---|---|
| `Content-Security-Policy` | `'self'` only, `data:` images, no framing | same |
| `X-Content-Type-Options` | `nosniff` | same |
| `Referrer-Policy` | `no-referrer` | same |
| `Cache-Control` | `private, max-age=31536000, immutable` | `no-cache` |

- The policy fits how the build loads code: no inline script and no inline style element (`WEB.md`, Hosting). A change to the build that breaks this rule needs a change to the policy in `gateway/Caddyfile`.
- Vite puts a content hash in every file name under `/assets/`, so a file never changes under its name. `index.html` names the current files, so the browser checks it on every load.
- `private`: the files are behind the login, so a shared cache must not keep them.
- The bucket sets no header of its own. Object metadata stays empty, so all header rules live in one file.
- The gateway's own responses are `/healthz`, `401` and `405`, with no body to run. The backend sends JSON and SSE only, so it gets no CSP.

## Container

- One Serverless Container, port 8080, `min_scale` 1, `max_scale` 2. Image `nosey-gateway` from `caddy:2.11-alpine` with `gateway/Caddyfile`.
- Caddy runs as the user `caddy`, not root. Port 8080 needs no capability.
- It joins the private network to reach the backend private endpoint. It has no private endpoint of its own.
- `auto_https off`: Scaleway ends TLS for the custom domains.

| Name | Kind | Value |
|---|---|---|
| `BACKEND_PRIVATE_URL` | variable | backend private endpoint |
| `WEB_BUCKET_URL` | variable | website endpoint of the web bucket |
| `GATEWAY_BASIC_AUTH_USER` | variable | `nosey` |
| `GATEWAY_BASIC_AUTH_HASH` | secret | bcrypt hash of the basic auth password |

## Checks

`gateway/scripts/test.sh` checks each route of the table above, the headers the upstreams get, the headers of the dashboard files, and that SSE is not buffered. A stub stands in for each upstream. CI runs it in `gateway.yml`.

## Local stack

`infra/local/compose.yaml` has the profile `stack`: postgres, backend, web and gateway. Only the gateway has a host port (`8380`). The user is `nosey`, the password `local-dashboard-pw`.

- `web` stands in for the bucket. It is a plain Caddy file server on `web/dist`, with no rewrite and no headers. So the gateway does the same work as in production.
- Build `web/dist` first. `pnpm --filter web build --watch` builds again on each change. Reload the page to see it.

```
pnpm --filter web build
docker compose -f infra/local/compose.yaml --profile stack up -d --build
BASE_URL=http://localhost:8380 backend/scripts/fake-session.sh
```
