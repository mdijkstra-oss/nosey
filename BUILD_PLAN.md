# Build plan (overnight, 2026-12-04)

Goal: build every part from `architecture/`, test it locally, deploy it, and leave a report. The docs are the spec. When code and docs disagree, fix the code, or change the doc in the same commit and say why.

## Hard rules

- Send no email and no other outbound message. Reading mail is allowed. Submission is the owner's job.
- No deploy until phase 4 (local integration and review) is green.
- Never print a secret value in a log, a commit or the report.
- No destructive action outside this project: no change to the homepage infra, its records or its project.
- Watch subagents by their output at intervals. Repetition means a loop: stop it and take over. Do not wait for an agent to exit.
- When a step is blocked, write it in `REPORT.md` and continue with work that does not depend on it.
- Commit after each verified step, on `main`. Push only in phase 5.

## Phase 0: setup (sequential, about 20 min)

| Step | Verify |
|---|---|
| Merge `docs/design-review` into `main` | `git log` shows the docs on `main` |
| Move the values from `temp.md` to `infra/.env`. Delete `temp.md` | `infra/.env` is gitignored (`git check-ignore`). `temp.md` is gone |
| Root scaffold: pnpm workspace, `packageManager`, Go module, `.githooks/pre-commit` with gitleaks, `.env.example` per app | `pnpm install` and `go build ./...` pass. A test commit with a fake key is refused by the hook, then removed |
| gitleaks over the full history (Docker image) | no findings |

## Phase 1: contract (sequential, about 30 min)

The wire shapes come first, because all three apps depend on them.

| Step | Verify |
|---|---|
| `packages/contract/fixtures`: valid and invalid fixtures for every variant in `ARCHITECTURE.md` (Fixtures) | every file parses as JSON. The layout test (names, valid and invalid per variant) passes, and fails once when one fixture is renamed |

## Phase 2: parallel tracks (subagents, each in its own git worktree, about 2 to 3 h)

Each track gets the docs, the fixtures and `AGENTS.md`. Each track runs its own tests and returns a branch. Tracks touch only their own folder.

| Track | Folder | Done when |
|---|---|---|
| A. Backend | `backend/` | `go test ./...` green, including integration tests against the Compose Postgres. `go vet` with `givenwhenthen` and `nooffset` clean. `go-arch-lint check` clean. `fake-session.sh` against `go run` gives rows. Docker image builds for `linux/amd64` |
| B. Web | `web/`, `packages/eslint-rules` | `tsc`, ESLint (with `given-when-then`), `depcruise` and Vitest green. `vite build` passes. Docker image (Caddy) builds |
| C. Extension | `extension/` | `tsc`, ESLint, `depcruise` and Vitest green, including the URL detector and the manifest generator. `build.ts` makes a zip with `manifest.json` at the root |
| D. Infra and CI | `infra/`, `.github/` | `tofu fmt -check` and `tofu validate` pass. `actionlint` and `shellcheck` pass. `make plan` runs (plan only, no apply) |

Rules for every track:
- Each new check (lint rule, analyzer, contract test) is seen failing once: add a bad case, see the failure, remove it. Then the rule moves to ✅ in `AGENTS.md`.
- Every test follows Given, When, Then.

Merge order: A, then B and C, then D. After each merge, the full test suite runs on `main`.

## Phase 3: local integration (sequential, about 1 h)

| Step | Verify |
|---|---|
| Compose: Postgres, backend, web (the Caddy image) | `/healthz` answers on both. `/v1/events` without auth gives `401` |
| `fake-session.sh` | session and events in the database. `nosey_app` cannot `DELETE` (the audit test) |
| Dashboard in the browser (chrome-devtools) through Caddy | basic auth prompt. Sessions list, log list, facet counts. A new fake event appears live without a reload. Replay plays, pauses, changes speed and scrubs. Screenshots go in the report |
| Extension bundle in a test page with a stub `browser` API | the overlay shows events. `pushState` and `popstate` give one `navigation` each. A submit gives `form_submitted`. The forward queue retries on `401` |

## Phase 4: review gate before deploy (about 45 min)

- Three review subagents on the full code: correctness, security, and rules (`AGENTS.md` and docs compared with code).
- Fix every BLOCKER and MAJOR finding. Run all tests again.
- Gate: all tests green, no open BLOCKER.

## Phase 5: deploy (sequential, `INFRA.md` First deploy order, about 1 h)

| Step | Verify |
|---|---|
| 1. gitleaks on history, repo public, state bucket, passphrase | `gh repo view` shows public. Bucket exists in `nl-ams` |
| 2. `make apply`, no containers | apply clean. A second `make plan` shows no changes |
| 3. Push the first images | the tags are in the registry |
| 4. `make apply` with the tags | containers `ready`. Both `/healthz` answer over HTTPS on the custom domains |
| Smoke test | the dashboard asks for the password. `fake-session.sh` against production (real webhook secret) shows events live |
| 6. `make webhook` | `GET …/webhooks/` lists it |
| 7. Extension deploy | `GET …/extensions/` lists `nosey`. `WEBFUSE_EXTENSION_ID` stored |
| Push `main` | every workflow green (`gh run watch`, with a timeout) |
| 8. Real session (if the Space opens without a login) | webhook signature matched, events in the dashboard, CORS origin noted. Else: listed for the owner |

## Phase 6: final review and report

- One last review against the brief: every requirement points to code and a test or a screenshot.
- `REPORT.md` holds:
  - what is live, with URLs
  - what was tested, and how
  - open items for the owner
  - deviations from the docs
  - the cost of what was created
