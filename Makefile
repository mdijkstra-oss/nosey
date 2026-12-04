.PHONY: hooks secrets-scan test api check

# Git cannot version core.hooksPath, so a fresh clone has no hooks until this runs.
hooks:
	git config core.hooksPath .githooks

# The pre-push hook runs only the checks for the changed files. This runs all of them, as the tag pipeline does.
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
