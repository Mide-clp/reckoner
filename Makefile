# Half-Life. A rename is one change: the display name lives in
# core/internal/app/app.go; these are the build names.
BINARY  ?= half-life
PROJECT ?= half-life
MODULE  ?= github.com/mide-clp/half-life/core
TEST_PG_PORT ?= 5542
TEST_PG ?= $(PROJECT)-test-pg
SOLANA_PORT ?= 5892
SOLANA_IMAGE ?= anzaxyz/agave:v2.3.13
TEST_SOLANA ?= $(PROJECT)-solana
COMPOSE = docker compose -p $(PROJECT)

# Developer shortcuts only. The app itself needs none of these: after
# `cp .env.example .env && docker compose up` every feature works, and
# scheduled work (collection, editions, memos, recordings, dumps) runs in
# the containers.
.PHONY: up down record build vet test check test-db test-db-stop synth drill scan solana-up solana-down

up: ## docker compose up (recorded data with no keys, live with a CoinGecko key)
	$(COMPOSE) up --build

down:
	$(COMPOSE) down

record: ## copy the newest weekly recording from DATA_DIR into fixtures/recorded, after the secret scan
	@d=$$(ls -1d $${DATA_DIR:-./data}/recordings/*/ 2>/dev/null | tail -1); test -n "$$d" || { echo "no recording in $${DATA_DIR:-./data}/recordings yet"; exit 1; }; \
	python3 scripts/check-no-secrets.py "$$d" && mkdir -p fixtures/recorded && cp "$$d"* fixtures/recorded/ && echo "copied $$d"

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

solana-up: ## a local test validator on 127.0.0.1:$(SOLANA_PORT) (Memo program built in)
	@docker rm -f $(TEST_SOLANA) >/dev/null 2>&1 || true
	docker run -d --name $(TEST_SOLANA) --platform linux/amd64 -p 127.0.0.1:$(SOLANA_PORT):8899 --entrypoint solana-test-validator $(SOLANA_IMAGE) --ledger /tmp/ledger --reset --quiet >/dev/null
	@until curl -s -m 3 http://127.0.0.1:$(SOLANA_PORT) -H 'content-type: application/json' -d '{"jsonrpc":"2.0","id":1,"method":"getHealth"}' | grep -q ok; do sleep 2; done

solana-down:
	@docker rm -f $(TEST_SOLANA) >/dev/null 2>&1 || true

drill: ## the memo path on a local validator with a key made in memory, then editions anchored end to end
	$(MAKE) solana-up
	$(MAKE) test-db
	cd core && go run ./cmd/$(BINARY) memodrill && HALFLIFE_TEST_SOLANA_RPC=http://127.0.0.1:$(SOLANA_PORT) HALFLIFE_TEST_DATABASE_URL=postgres://postgres:test-only@127.0.0.1:$(TEST_PG_PORT)/postgres?sslmode=disable go test -run TestAnchorOnLocalValidator -count=1 ./internal/editions/ ./internal/daybook/ ; s=$$?; cd .. && $(MAKE) solana-down test-db-stop; exit $$s

scan: ## no keys, tokens or private files in what git would publish
	python3 scripts/check-no-secrets.py

COPY_LINT_PATHS ?= web/src core/internal
include platform/copy-lint.mk
