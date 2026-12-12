GOOSE ?= ledger/.bin/goose
PROTOC ?= protoc
LEDGER_MIGRATION := 00001_create_budgets_and_expenses
LEDGER_PROTO := proto/ledger/v1/ledger.proto

.PHONY: migrate-up migrate-down proto

migrate-up migrate-down:
	@set -eu; \
	database_url="$${DATABASE_URL:-$${LEDGER_DATABASE_URL:-}}"; \
	: "$${database_url:?Set DATABASE_URL to the PostgreSQL connection string}"; \
	migration_dir=$$(mktemp -d); \
	migration_file="$$migration_dir/$(LEDGER_MIGRATION).sql"; \
	trap 'rm -f -- "$$migration_file"; rmdir -- "$$migration_dir"' EXIT; \
	cat "ledger/migrations/$(LEDGER_MIGRATION).up.sql" \
	    "ledger/migrations/$(LEDGER_MIGRATION).down.sql" > "$$migration_file"; \
	"$(GOOSE)" -dir "$$migration_dir" postgres "$$database_url" $(@:migrate-%=%)

proto:
	$(PROTOC) -I ./proto --go_out=./ledger --go_opt=paths=source_relative \
		--go-grpc_out=./ledger --go-grpc_opt=paths=source_relative $(LEDGER_PROTO)
	$(PROTOC) -I ./proto --go_out=./gateway --go_opt=paths=source_relative \
		--go-grpc_out=./gateway --go-grpc_opt=paths=source_relative \
		--go_opt=Mledger/v1/ledger.proto=gateway/ledger/v1 \
		--go-grpc_opt=Mledger/v1/ledger.proto=gateway/ledger/v1 $(LEDGER_PROTO)
