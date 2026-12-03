.PHONY: hooks secrets-scan test

# Git cannot version core.hooksPath, so a fresh clone has no hooks until this runs.
hooks:
	git config core.hooksPath .githooks

secrets-scan:
	gitleaks git --redact --no-banner .

test:
	cd backend && go test ./...
	pnpm -r test
