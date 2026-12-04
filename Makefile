.PHONY: hooks secrets-scan test api check

# Git cannot version core.hooksPath, so a fresh clone has no hooks until this runs.
hooks:
	git config core.hooksPath .githooks

# Every CI check on this machine. The pre-push hook runs the ones for the changed files.
check:
	CHECK_ALL=1 scripts/check.sh

secrets-scan:
	gitleaks git --redact --no-banner .

test:
	cd backend && go test ./...
	pnpm -r test

# After a change to a Go wire type: backend/openapi.json, then the TypeScript types from it.
api:
	$(MAKE) -C backend openapi
	pnpm --filter @nosey/api generate
