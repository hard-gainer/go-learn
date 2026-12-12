GOOSE ?= ledger/.bin/goose
PROTOC ?= protoc
COMPOSE ?= docker compose
LEDGER_MIGRATION := 00001_create_budgets_and_expenses
LEDGER_PROTO := proto/ledger/v1/ledger.proto

.PHONY: build test migrate-up migrate-down compose-up compose-down logs proto

build:
	mkdir -p bin
	go -C gateway build -o ../bin/gateway .
	go -C ledger build -o ../bin/ledger .

test:
	go test ./...
	go -C gateway test ./...
	go -C ledger test ./...

migrate-up migrate-down:
	@set -eu; \
	database_url="$${DATABASE_URL:-}"; \
	if [ -z "$$database_url" ] && [ -f .env ]; then \
		environment=$$($(COMPOSE) config --environment); \
		database_url=$$(printf '%s\n' "$$environment" | sed -n 's/^DATABASE_URL=//p'); \
	fi; \
	database_url="$${database_url:-$${LEDGER_DATABASE_URL:-}}"; \
	: "$${database_url:?Set DATABASE_URL to the PostgreSQL connection string}"; \
	migration_dir=$$(mktemp -d); \
	migration_file="$$migration_dir/$(LEDGER_MIGRATION).sql"; \
	trap 'rm -f -- "$$migration_file"; rmdir -- "$$migration_dir"' EXIT; \
	cat "ledger/migrations/$(LEDGER_MIGRATION).up.sql" \
	    "ledger/migrations/$(LEDGER_MIGRATION).down.sql" > "$$migration_file"; \
	"$(GOOSE)" -dir "$$migration_dir" postgres "$$database_url" $(@:migrate-%=%)

compose-up:
	$(COMPOSE) up -d --build --wait

compose-down:
	$(COMPOSE) down

logs:
	$(COMPOSE) logs -f gateway ledger db

proto:
	$(PROTOC) -I ./proto --go_out=./ledger --go_opt=paths=source_relative \
		--go-grpc_out=./ledger --go-grpc_opt=paths=source_relative $(LEDGER_PROTO)
	$(PROTOC) -I ./proto --go_out=./gateway --go_opt=paths=source_relative \
		--go-grpc_out=./gateway --go-grpc_opt=paths=source_relative \
		--go_opt=Mledger/v1/ledger.proto=gateway/ledger/v1 \
		--go-grpc_opt=Mledger/v1/ledger.proto=gateway/ledger/v1 $(LEDGER_PROTO)
