.PHONY: vet lint test test-unit up down dev openapi

GIVENWHENTHEN := $(CURDIR)/bin/givenwhenthen

# go vet with the standard analyzers, then with givenwhenthen.
vet:
	go vet ./...
	go build -o $(GIVENWHENTHEN) ./analyzers/cmd/givenwhenthen
	go vet -vettool=$(GIVENWHENTHEN) ./...

lint:
	golangci-lint run ./...
	go-arch-lint check

# Integration tests skip unless NOSEY_TEST_DATABASE_URL and NOSEY_TEST_APP_DATABASE_URL are set (see .env.example).
test:
	go test ./...

# Writes openapi.json from the Huma routes. No database needed.
openapi:
	go test ./cmd/server -run TestOpenAPIDocumentIsCommitted -update

# The backend with live reload (air). Restarts on every .go or .sql change.
dev:
	go run github.com/air-verse/air@v1.67.4

up:
	docker compose -f ../infra/local/compose.yaml up -d --wait

down:
	docker compose -f ../infra/local/compose.yaml down
