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
KEYS ?= $(abspath ../../.keys)
KEY_FILE ?= $(KEYS)/coingecko_api_key
RPC_FILE ?= $(KEYS)/solana_rpc_url
PUBLISHER_FILE ?= $(KEYS)/half_life_publisher.json
COMPOSE = docker compose -p $(PROJECT)
# compose reads the key file paths from the environment
export KEY_FILE RPC_FILE PUBLISHER_FILE

.PHONY: up down live record build vet test check test-db test-db-stop synth drill scan solana-up solana-down proof-run keyfiles

up: ## replay mode (or live, if .env holds a key)
	$(COMPOSE) up --build

down:
	$(COMPOSE) down

# A missing file would be mounted as a new directory; an empty one is fine
# (the service treats it as no key and picks the value up once it is pasted).
keyfiles:
	@for f in "$(KEY_FILE)" "$(RPC_FILE)"; do test -f "$$f" || { echo "missing key file $$f (an empty file is fine)"; exit 1; }; done

live: keyfiles ## live mode; the key files are re-read before each use
	$(COMPOSE) -f compose.yaml -f compose.live.yaml up --build -d

record: keyfiles ## write what live mode collected to fixtures/recorded (wallets masked)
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

solana-up: ## a local test validator on 127.0.0.1:$(SOLANA_PORT) (Memo program built in)
	@docker rm -f $(TEST_SOLANA) >/dev/null 2>&1 || true
	docker run -d --name $(TEST_SOLANA) --platform linux/amd64 -p 127.0.0.1:$(SOLANA_PORT):8899 --entrypoint solana-test-validator $(SOLANA_IMAGE) --ledger /tmp/ledger --reset --quiet >/dev/null
	@until curl -s -m 3 http://127.0.0.1:$(SOLANA_PORT) -H 'content-type: application/json' -d '{"jsonrpc":"2.0","id":1,"method":"getHealth"}' | grep -q ok; do sleep 2; done

solana-down:
	@docker rm -f $(TEST_SOLANA) >/dev/null 2>&1 || true

drill: ## the memo path on a local validator with a key made in memory, then editions anchored end to end
	$(MAKE) solana-up
	$(MAKE) test-db
	cd core && go run ./cmd/$(BINARY) memodrill && HALFLIFE_TEST_SOLANA_RPC=http://127.0.0.1:$(SOLANA_PORT) HALFLIFE_TEST_DATABASE_URL=postgres://postgres:test-only@127.0.0.1:$(TEST_PG_PORT)/postgres?sslmode=disable go test -run TestAnchorOnLocalValidator -count=1 ./internal/editions/ ; s=$$?; cd .. && $(MAKE) solana-down test-db-stop; exit $$s

proof-run: keyfiles ## the operator's mainnet proof run (key in .keys/half_life_publisher.json); EDITION=n or pending
	@grep -q '[^[:space:]]' "$(PUBLISHER_FILE)" 2>/dev/null || { echo "the publisher key file $(PUBLISHER_FILE) is missing or empty"; exit 1; }
	$(COMPOSE) -f compose.yaml -f compose.live.yaml -f compose.publisher.yaml run --rm core anchor $(or $(EDITION),pending)

scan: ## no keys, tokens or private files in what git would publish
	python3 scripts/check-no-secrets.py
