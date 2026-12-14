ifneq (,$(wildcard .env))
include .env
export
endif

.PHONY: build test migrate-up migrate-down compose-up compose-down logs proto

build:
	go build -C services/gateway -o ../../bin/gateway .
	go build -C services/ledger -o ../../bin/ledger ./cmd/server
	go build -C services/auth -o ../../bin/auth ./cmd/server

test:
	go test -C services/ledger ./...
	go test -C services/gateway ./...
	go test -C services/auth ./...

migrate-up:
	goose -dir services/ledger/migrations postgres "$(DATABASE_URL)" up
	goose -dir services/auth/migrations -table goose_auth_version postgres "$(DATABASE_URL)" up

migrate-down:
	goose -dir services/auth/migrations -table goose_auth_version postgres "$(DATABASE_URL)" down
	goose -dir services/ledger/migrations postgres "$(DATABASE_URL)" down

compose-up:
	docker compose up -d --build

compose-down:
	docker compose down

logs:
	docker compose logs -f gateway db

proto:
	protoc -I ./proto \
		--go_out=./services/ledger --go_opt=paths=source_relative \
		--go-grpc_out=./services/ledger --go-grpc_opt=paths=source_relative \
		proto/ledger/v1/ledger.proto
	protoc -I ./proto \
		--go_out=./services/gateway --go_opt=paths=source_relative \
		--go-grpc_out=./services/gateway --go-grpc_opt=paths=source_relative \
		proto/ledger/v1/ledger.proto
	protoc -I ./proto \
		--go_out=./services/auth --go_opt=paths=source_relative \
		--go-grpc_out=./services/auth --go-grpc_opt=paths=source_relative \
		proto/auth/v1/auth.proto
	protoc -I ./proto \
		--go_out=./services/gateway --go_opt=paths=source_relative \
		--go-grpc_out=./services/gateway --go-grpc_opt=paths=source_relative \
		proto/auth/v1/auth.proto
