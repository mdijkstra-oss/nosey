.PHONY: vet lint test test-unit up down

NOSEYVET := $(CURDIR)/bin/noseyvet

# go vet with the standard analyzers, then with givenwhenthen and nooffset.
vet:
	go vet ./...
	go build -o $(NOSEYVET) ./analyzers/cmd/noseyvet
	go vet -vettool=$(NOSEYVET) ./...

lint:
	go-arch-lint check

# Integration tests skip unless NOSEY_TEST_DATABASE_URL and NOSEY_TEST_APP_DATABASE_URL are set (see .env.example).
test:
	go test ./...

up:
	docker compose -f ../infra/local/compose.yaml up -d --wait

down:
	docker compose -f ../infra/local/compose.yaml down
