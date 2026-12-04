# Backend

Go backend. Decisions and their reasons: [`architecture/BACKEND.md`](../architecture/BACKEND.md). The whole stack with the gateway: [root README](../README.md#run-locally).

## Run locally

Needs Docker and Go.

1. `cp .env.example .env`
2. `make up`
3. `make dev`
4. `scripts/fake-session.sh` (add `ENDED=1` to also end the session, `BASE_URL=http://localhost:8380` for the local stack with the gateway).

## Before a push

1. Once: `make -C .. hooks`. The pre-push hook then runs the CI checks.
2. After a route or type change: `make openapi`, then commit `openapi.json`.

## After a production deploy

1. In the access log, check that two clients get two different `client_ip` values.
2. When the Webfuse extension origin changes, read the `Origin` of an ingest request in the access log and set `BACKEND_CORS_ORIGIN` to it.
