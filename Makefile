# Half-Life. A rename is one change: the display name lives in
# core/internal/app/app.go; these are the build names.
BINARY  ?= half-life
PROJECT ?= half-life
MODULE  ?= github.com/mide-clp/half-life/core
TEST_PG_PORT ?= 5542
TEST_PG ?= $(PROJECT)-test-pg
KEY_FILE ?= ../../.keys/coingecko_api_key
COMPOSE = docker compose -p $(PROJECT)

.PHONY: up down live record build vet test check test-db test-db-stop synth drill scan

up: ## replay mode (or live, if .env holds a key)
	$(COMPOSE) up --build

down:
	$(COMPOSE) down

live: ## live mode with the key read from KEY_FILE
	$(COMPOSE) -f compose.yaml -f compose.live.yaml up --build -d

record: ## write what live mode collected to fixtures/recorded (wallets masked)
	mkdir -p fixtures/recorded
	$(COMPOSE) -f compose.yaml -f compose.live.yaml run --rm -v $(CURDIR)/fixtures/recorded:/out core record /out
	python3 scripts/check-no-secrets.py fixtures/recorded

build:
	cd core && go build -o ../bin/$(BINARY) ./cmd/$(BINARY)

vet:
	cd core && gofmt -l . | (! grep .) && go vet ./...

test-db: ## a throwaway Postgres on 127.0.0.1:$(TEST_PG_PORT)
	@docker rm -f $(TEST_PG) >/dev/null 2>&1 || true
	docker run -d --name $(TEST_PG) -e POSTGRES_PASSWORD=test-only -p 127.0.0.1:$(TEST_PG_PORT):5432 postgres:16-alpine >/dev/null
	@until docker exec $(TEST_PG) pg_isready -U postgres >/dev/null 2>&1; do sleep 1; done

test-db-stop:
	@docker rm -f $(TEST_PG) >/dev/null 2>&1 || true

test: ## unit and database tests; the test database is removed after
	$(MAKE) test-db
	cd core && HALFLIFE_TEST_DATABASE_URL=postgres://postgres:test-only@127.0.0.1:$(TEST_PG_PORT)/postgres?sslmode=disable go test ./... ; s=$$?; cd .. && $(MAKE) test-db-stop; exit $$s

check: vet test scan

synth: ## regenerate the synthetic set
	cd core && go run ./cmd/$(BINARY) synth ../fixtures/synthetic

drill: ## one memo on devnet with a key made in memory
	cd core && go run ./cmd/$(BINARY) memodrill

scan: ## no keys, tokens or private files in what git would publish
	python3 scripts/check-no-secrets.py
