APP_NAME := task-management-backend
IMAGE_NAME := task-management-backend
FORCE_VERSION ?= 1

# Repo root (so migrate-up works even if `make -C /path/to/repo migrate-up`)
ROOT := $(dir $(abspath $(lastword $(MAKEFILE_LIST))))

.PHONY: run test build migrate-up migrate-down migrate-force sqlc docker-build docker-run tidy docs-orvibo-paths openapi-bundle api-gen api-tools

run:
	go run ./cmd/api

test:
	go test ./...

build:
	mkdir -p bin
	go build -o ./bin/api ./cmd/api
	go build -o ./bin/migrate ./cmd/migrate

migrate-up:
	cd $(ROOT) && go run ./cmd/migrate up

migrate-down:
	cd $(ROOT) && go run ./cmd/migrate down

migrate-force:
	cd $(ROOT) && go run ./cmd/migrate force $(FORCE_VERSION)

sqlc:
	sqlc generate

swagger:
	go run github.com/swaggo/swag/cmd/swag@latest init -g cmd/api/main.go -o docs

docker-build:
	docker build -t $(IMAGE_NAME) .

docker-run: docker-build
	docker run --rm -p 8080:8080 --env-file .env $(IMAGE_NAME)

docker-dev:
	docker compose up --watch

docker-dev-down:
	docker compose down

tidy:
	go mod tidy
