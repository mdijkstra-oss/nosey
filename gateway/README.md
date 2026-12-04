# gateway

Caddy gateway, the only public entry. The decisions are in [architecture/GATEWAY.md](../architecture/GATEWAY.md).

## Test

Needs Docker and curl.

```
gateway/scripts/test.sh
```

## Local stack

1. `pnpm --filter web build`. The gateway serves `web/dist`. `pnpm --filter web build --watch` builds again on each change.
2. `docker compose -f infra/local/compose.yaml --profile stack up -d --build`
3. Open http://localhost:8380. User `nosey`, password `local-dashboard-pw`.
4. `BASE_URL=http://localhost:8380 backend/scripts/fake-session.sh` sends a session and a few events.

## Deploy

- A push to `main` that changes `gateway/` deploys it (`.github/workflows/gateway.yml`).
- Manual deploy: `scripts/deploy-container.sh gateway`.
- Dashboard password: `make -C infra get KEY=basic_auth_password`.
