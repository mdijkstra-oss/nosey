# Gateway architecture

Caddy container in `/gateway`, the only public entry. The Scaleway resources and upstream URLs are in `INFRA.md`. Setup and checks are in [gateway/README.md](../gateway/README.md).

- Only the gateway asks for the login. The backend has no auth code. The web bucket holds only the built files.
- Webfuse keeps its webhook URL: `https://nosey-api.mdijkstra.dev/webhooks/webfuse`.

## Routes

The routes are in `gateway/Caddyfile`. `gateway/scripts/test.sh` checks each one.

- Both hosts serve the same routes. Each route has its own check, so a split per host adds a route table and protects nothing more. The dashboard also answers on `nosey-api.mdijkstra.dev`, behind the same login.
- The dashboard only reads, so `/v1/*` behind the login allows only `GET` and `HEAD`. Only the webhook writes.
- Only a `POST` to the exact path `/webhooks/webfuse` passes without the login. Another spelling of the path (letter case, a doubled or trailing slash, a dot segment, percent-encoding) gets `401`. Why: a path that the gateway and the backend read differently would be a way around the login (`gateway/scripts/test.sh`).
- A missing asset gets the bucket's error answer. Without an error document, the Scaleway docs do not say what that answer is.
- Each container has an HTTP health check on `/healthz`. The Scaleway docs say that the probe calls a path on the container ([glossary](https://github.com/scaleway/docs-content/blob/main/pages/serverless-containers/concepts/glossary.mdx), Health check). They do not say through which endpoint, or if it works with the public endpoint off.

## Login

- Caddy `basic_auth` with bcrypt. A `401` carries `WWW-Authenticate`, so the browser asks for the password. Then it sends `Authorization` on every same-origin request, the SSE stream included.
- The Caddyfile parser turns on the `basic_auth` hash cache (Caddy source, `modules/caddyhttp/caddyauth/caddyfile.go`). So bcrypt runs once per instance for each new login, not on every request.
- The gateway removes `Authorization` before it forwards. The upstreams do not need it, and the private endpoint is plain HTTP.
- Accepted risk: the login only keeps the dashboard private. It is not hardened against an attacker. There is no rate limit and no lockout, and each new wrong password costs the gateway one bcrypt compare. The gateway writes no access log, so wrong logins leave no trace.

## Forwarding

- The `Host` header is the upstream host for both upstreams. The Scaleway docs do not say how the private endpoint routes a request. The upstream host is what `curl` sends in the documented example ([use-private-networks](https://github.com/scaleway/docs-content/blob/main/pages/serverless-containers/network-and-security/use-private-networks.mdx)). The website endpoint name holds the bucket name.
- The gateway reaches the bucket over the internet. A container on a private network still sends internet traffic through its public interface ([containers-private-networks](https://github.com/scaleway/docs-content/blob/main/pages/serverless-containers/network-and-security/containers-private-networks.mdx), Features).
- Caddy flushes a `text/event-stream` response at once, so SSE is not buffered ([Caddy docs, reverse_proxy](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy#flush_interval)). Do not set `flush_interval`: a negative value keeps the upstream request open after the client leaves.
- `auto_https off`: Scaleway ends TLS for the custom domains.

## Security headers

The gateway sets the security and cache headers of the dashboard files in `gateway/Caddyfile`, not the bucket.

- HSTS and `nosniff` are on every answer, error answers included. The CSP, `Referrer-Policy` and `Cache-Control` are on the dashboard files only.
- A browser ignores HSTS over plain HTTP, so the local stack still works.
- The policy fits the build: no inline script and no inline style element (`WEB.md`, Hosting). A build change that breaks this needs a policy change in `gateway/Caddyfile`.
- Vite puts a content hash in every file name under `/assets/`, so a file never changes under its name. `index.html` names the current files, so the browser checks it on every load.
- `private`: the files are behind the login, so a shared cache must not keep them.
- The gateway's own responses (`/healthz`, `401`, `405`) have no body to run. The backend sends only JSON and SSE. So neither gets a CSP.

## Local stack

The profile `stack` of `infra/local/compose.yaml` runs the gateway in front of the backend and the web files, as in production. The steps are in [gateway/README.md](../gateway/README.md#local-stack).
