# web

The Vue dashboard. Decisions and their reasons are in [architecture/WEB.md](../architecture/WEB.md).

## Run locally

1. Start the backend as in the [root README](../README.md#run-locally).
2. `pnpm install` in the repository root.
3. `pnpm --filter web dev`, then open the URL Vite prints.

Vite forwards `/v1` to `WEB_DEV_BACKEND_URL` (default `http://localhost:8080`, see `.env.example`) with no login. To run the dashboard behind the gateway with its login, use the local stack in the root README.

## Check

`make check` in the repository root runs every check.

## Deploy

A tag `v*` deploys the dashboard with the other parts (`.github/workflows/deploy.yml`).
