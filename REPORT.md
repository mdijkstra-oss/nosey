# Overnight report

## Phase 0: setup

- Docs merged into `main` (fast-forward).
- `temp.md` values moved to `infra/.env` (gitignored, checked with `git check-ignore`). `temp.md` deleted.
- Webfuse facts checked with read-only API calls: Space 4933 is `solo`. The API host is `https://surfly.online`. Storage app 5476 ("Default Storage").
- Root scaffold: pnpm workspace (pnpm 12.16.1, Node 26), Go module (Go 1.26.11 toolchain), `.env.example` per app.
- `.githooks/pre-commit` runs gitleaks. Seen failing: a staged file with a fake AWS key and a private key was refused (2 leaks found), then removed.
- gitleaks over the full history: no leaks.
