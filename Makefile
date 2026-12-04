.PHONY: hooks secrets-scan test api

# Git cannot version core.hooksPath, so a fresh clone has no hooks until this runs.
hooks:
	git config core.hooksPath .githooks

secrets-scan:
	gitleaks git --redact --no-banner .

test:
	cd backend && go test ./...
	pnpm -r test

# After a change to a Go wire type: backend/openapi.json, then the TypeScript types from it.
api:
	$(MAKE) -C backend openapi
	pnpm --filter @nosey/api generate
