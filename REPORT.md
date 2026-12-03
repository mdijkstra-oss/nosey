# Overnight report

## Phase 0: setup

- Docs merged into `main` (fast-forward).
- `temp.md` values moved to `infra/.env` (gitignored, checked with `git check-ignore`). `temp.md` deleted.
- Webfuse facts checked with read-only API calls: Space 4933 is `solo`. The API host is `https://surfly.online`. Storage app 5476 ("Default Storage").
- Root scaffold: pnpm workspace (pnpm 12.16.1, Node 26), Go module (Go 1.26.11 toolchain), `.env.example` per app.
- `.githooks/pre-commit` runs gitleaks. Seen failing: a staged file with a fake AWS key and a private key was refused (2 leaks found), then removed.
- gitleaks over the full history: no leaks.

## Phase 1: contract

- `packages/contract/fixtures`: 6 valid variants (`ingest.navigation`, `ingest.form_submitted`, `dashboard.sessions_page`, `dashboard.events_page`, `dashboard.facets`, `dashboard.sse_session`) and 12 invalid cases.
- Layout test passes. Seen failing: a renamed fixture (`dashboard.Facets.json`) failed the name and pairing checks, then was restored.
- The invalid fixture name now includes the variant (`invalid/<boundary>.<variant>.<case>.json`), so the pairing can be checked. `ARCHITECTURE.md` updated.
- The fixture rule moved to ✅ in `AGENTS.md`.

## Phase 2: parallel tracks

### Track D: infra and CI (merged)

- OpenTofu for every resource in `INFRA.md`, `Makefile`, `scripts/webfuse-webhook.sh`, five workflows with actions pinned by SHA.
- Checks: `tofu fmt`, `tofu validate`, actionlint, shellcheck, lychee (offline) all clean. Each seen failing once. The webhook script was tested against a local mock server only.
- Variable validations tested with `tofu plan` in a scratch copy with no backend and no resources.
- Deviations:
  - `PORT` is set by Scaleway from the container port.
  - The database needs a first admin user. `nosey_admin` gets a write-only password.
  - The volume is `sbs_5k`, 5 GB.
  - GitHub refuses empty variables, so the container ids and the extension id are created once they have values.
- Registry namespace renamed to `nosey-mdijkstra`, because the name is global across Scaleway.
