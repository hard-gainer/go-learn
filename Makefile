COMPOSE ?= docker compose
PROTOC ?= protoc
PROTO_INCLUDES ?=
LEDGER_PROTO := proto/ledger/v1/ledger.proto
AUTH_PROTO := proto/auth/v1/auth.proto
MODULES := auth gateway ledger

.PHONY: build test migrate-up migrate-down compose-up compose-down logs proto

build:
	mkdir -p bin
	@set -e; for module in $(MODULES); do go -C "$$module" build -o "../bin/$$module" .; done

test:
	go test ./...
	@set -e; for module in $(MODULES); do go -C "$$module" test ./...; done

migrate-up migrate-down:
	$(COMPOSE) run --rm migrate $(@:migrate-%=%)

compose-up:
	$(COMPOSE) up -d --build --wait

compose-down:
	$(COMPOSE) down

logs:
	$(COMPOSE) logs -f gateway ledger auth db redis

proto:
	$(PROTOC) -I ./proto $(PROTO_INCLUDES) --go_out=./ledger --go_opt=paths=source_relative \
		--go-grpc_out=./ledger --go-grpc_opt=paths=source_relative $(LEDGER_PROTO)
	$(PROTOC) -I ./proto $(PROTO_INCLUDES) --go_out=./auth --go_opt=paths=source_relative \
		--go-grpc_out=./auth --go-grpc_opt=paths=source_relative $(AUTH_PROTO)
	$(PROTOC) -I ./proto $(PROTO_INCLUDES) --go_out=./gateway --go_opt=paths=source_relative \
		--go-grpc_out=./gateway --go-grpc_opt=paths=source_relative \
		--go_opt=Mledger/v1/ledger.proto=gateway/ledger/v1 --go-grpc_opt=Mledger/v1/ledger.proto=gateway/ledger/v1 \
		--go_opt=Mauth/v1/auth.proto=gateway/auth/v1 --go-grpc_opt=Mauth/v1/auth.proto=gateway/auth/v1 \
		$(LEDGER_PROTO) $(AUTH_PROTO)
