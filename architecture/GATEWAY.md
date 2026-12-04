# Gateway architecture

Caddy container in `/gateway`. It is the only public entry. It holds both domains, the routes to the backend and the web container, and the dashboard login. Cross-part decisions are in `ARCHITECTURE.md`. The Scaleway resources are in `INFRA.md`.

## Why one gateway

- The backend and the web container have no public endpoint. Only the private network reaches them.
- The login is in one place. The backend has no auth code. The web container is a plain file server.
- The extension and Webfuse keep their URLs: `https://nosey-api.mdijkstra.dev/v1/events` and `https://nosey-api.mdijkstra.dev/webhooks/webfuse`.

## Routes

| Method | Path | Login | Goes to |
|---|---|---|---|
| any | `/healthz` | no | the gateway answers `200` |
| `OPTIONS`, `POST` | `/v1/events` | no | backend. The session id is the check (`BACKEND.md`, Session authentication) |
| `POST` | `/webhooks/webfuse` | no | backend. The HMAC signature is the check (`BACKEND.md`, Signature check) |
| `GET`, `HEAD` | `/v1/*` | yes | backend |
| any other | `/v1/*` | yes | `405` with `Allow: GET, HEAD` |
| any | every other path | yes | web |

- Both hosts serve the same routes. A split per host adds a second route table and protects nothing more, because each route has its own check. So the dashboard also answers on `nosey-api.mdijkstra.dev`, behind the same login.
- The dashboard only reads. Only ingest and the webhook write, and they skip the login.
- The gateway answers `/healthz` itself. The Scaleway health check of each container calls that container directly.

## Login

- Caddy `basic_auth` with bcrypt, realm `nosey`. A failed login gets `401` with `WWW-Authenticate: Basic realm="nosey"`, so the browser asks for the password. After that, the browser sends the `Authorization` header on every same-origin request, the SSE stream included.
- `GATEWAY_BASIC_AUTH_USER` holds the user (`nosey`). `GATEWAY_BASIC_AUTH_HASH` holds the bcrypt hash. OpenTofu takes the hash from `random_password.basic_auth.bcrypt_hash`. The plain password is only an OpenTofu output for the owner (`make get KEY=basic_auth_password`).
- The Caddyfile parser turns on the `basic_auth` hash cache (Caddy source, `modules/caddyhttp/caddyauth/caddyfile.go`). bcrypt therefore runs once per instance for each new login, not on every request.
- The gateway removes the `Authorization` header before it forwards. The upstreams do not need it, and the private endpoint is plain HTTP.

## Forwarding

- The upstreams are `BACKEND_PRIVATE_URL` and `WEB_PRIVATE_URL`, the private endpoints of the two containers. Scaleway documents the format `http://<CONTAINER_ID>.<PRIVATE_NETWORK_ID>.internal` ([use-private-networks](https://github.com/scaleway/docs-content/blob/main/pages/serverless-containers/network-and-security/use-private-networks.mdx)). OpenTofu sets the scheme, because the provider docs do not say if the `private_endpoint` attribute holds it.
- The `Host` header is the upstream host. The Scaleway docs do not say how the private endpoint routes a request. The upstream host is the value `curl` sends in the documented example.
- Caddy flushes a `text/event-stream` response at once, so SSE is not buffered ([Caddy docs, reverse_proxy](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy#flush_interval)). The Caddyfile does not set `flush_interval`: a negative value keeps the upstream request open after the client leaves.
- The container timeout (300 seconds) also cuts SSE streams. The gateway timeout must not be lower than the backend's. Both keep the default (`INFRA.md`).

## Client address

The backend rate limit per client IP must see the real client, also with the gateway in the path.

- Scaleway docs ([request-headers](https://github.com/scaleway/docs-content/blob/main/pages/serverless-containers/network-and-security/request-headers.mdx)): Scaleway sets `X-Real-IP` to the IP of the caller and overwrites a value the client sent. A client can change `X-Forwarded-For`. The docs do not say if Scaleway appends to `X-Forwarded-For`, and they do not list the addresses of the Scaleway proxy.
- The gateway reads the client from `X-Real-IP` (Caddy `client_ip_headers`). Caddy reads that header only from a trusted proxy. The proxy addresses are not documented, so the gateway trusts every peer (`trusted_proxies static 0.0.0.0/0 ::/0`). This is safe because the public side of the gateway is reachable only through the Scaleway proxy. On the private network, only nosey resources can reach it.
- The gateway replaces `X-Forwarded-For` with that one address before it forwards to the backend.
- The docs do not say if the private endpoint appends to `X-Forwarded-For`. The backend therefore keys the limit on the first entry, which the gateway wrote (`BACKEND.md`, Limits).
- The backend cannot use `X-Real-IP`: Scaleway sets it to the caller, and the caller of the backend is the gateway.

## Security headers

The web container sets `Content-Security-Policy`, `X-Content-Type-Options` and `Referrer-Policy` (`WEB.md`). The gateway forwards them unchanged.

- Reason: the policy depends on how the built app loads code (no inline script, Zod `jitless`). A change to the app and its policy then ships in one image.
- The gateway itself sends no HTML. Its own responses are `/healthz`, `401` and `405`, with no body to run.
- The backend sends JSON and SSE only, so it sets no CSP.

## Container

- One Serverless Container, port 8080, `min_scale` 1, `max_scale` 2. Image `nosey-gateway` from `caddy:2.11-alpine` with `gateway/Caddyfile`.
- Caddy runs as the user `caddy`, not root. Port 8080 needs no capability.
- It joins the private network to reach the private endpoints. It has no private endpoint of its own.
- `auto_https off`: Scaleway ends TLS for the custom domains.

| Name | Kind | Value |
|---|---|---|
| `BACKEND_PRIVATE_URL` | variable | backend private endpoint |
| `WEB_PRIVATE_URL` | variable | web private endpoint |
| `GATEWAY_BASIC_AUTH_USER` | variable | `nosey` |
| `GATEWAY_BASIC_AUTH_HASH` | secret | bcrypt hash of the basic auth password |

## Checks

`gateway/scripts/test.sh` builds the image, starts it between two stub upstreams in Docker, and checks each route in the table above:

- the login on the dashboard, the dashboard API and the webhook path with `GET`
- no login on `/healthz`, ingest, the preflight and the webhook
- `405` on writes to `/v1/*` other than ingest
- the backend gets one `X-Forwarded-For` entry from `X-Real-IP`, no `Authorization` header, and its own host name

CI runs it in `gateway.yml` on each pull request and before each deploy.

## Local stack

`infra/local/compose.yaml` has the profile `stack`: postgres, backend, web and gateway, built from the repository. Only the gateway has a host port (`8380`). The user is `nosey`, the password `local-dashboard-pw`.

```
docker compose -f infra/local/compose.yaml --profile stack up -d --build
BASE_URL=http://localhost:8380 backend/scripts/fake-session.sh
```
