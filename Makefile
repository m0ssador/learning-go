ifneq (,$(wildcard .env))
include .env
export
endif

.PHONY: build test migrate-up migrate-down compose-up compose-down logs proto

build:
	go build -C functions/gateway -o ../../bin/gateway .
	go build -C functions/ledger -o ../../bin/ledger ./cmd/server

test:
	go test -C functions/ledger ./...
	go test -C functions/gateway ./...

migrate-up:
	goose -dir functions/ledger/migrations postgres "$(DATABASE_URL)" up

migrate-down:
	goose -dir functions/ledger/migrations postgres "$(DATABASE_URL)" down

compose-up:
	docker compose up -d --build

compose-down:
	docker compose down

logs:
	docker compose logs -f gateway db

proto:
	protoc -I ./proto \
		--go_out=./functions/ledger --go_opt=paths=source_relative \
		--go-grpc_out=./functions/ledger --go-grpc_opt=paths=source_relative \
		proto/ledger/v1/ledger.proto
	protoc -I ./proto \
		--go_out=./functions/gateway --go_opt=paths=source_relative \
		--go-grpc_out=./functions/gateway --go-grpc_opt=paths=source_relative \
		proto/ledger/v1/ledger.proto
