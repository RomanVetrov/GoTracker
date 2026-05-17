ifneq (,$(wildcard .env))
include .env
export
endif

APP_NAME ?= gotracker
API_CMD ?= ./cmd/api
CONSUMER_CMD ?= ./cmd/consumer
BIN_DIR ?= bin
GO_CACHE ?= /tmp/go-build
LINT_PACKAGES ?= ./cmd/... ./internal/...
LINT_CACHE ?= /tmp/golangci-lint
COVERAGE_FILE ?= /tmp/gotracker.cover.out

GOOSE ?= $(shell go env GOPATH)/bin/goose
MIGRATIONS_DIR ?= migrations
DB_SSLMODE ?= disable
GOOSE_DRIVER ?= postgres
GOOSE_DBSTRING ?= host=$(DB_HOST) port=$(DB_PORT) user=$(DB_USER) password=$(DB_PASSWORD) dbname=$(DB_NAME) sslmode=$(DB_SSLMODE)

.PHONY: help build build-api build-consumer run run-consumer test lint fmt coverage \
	migrate migrate-status migrate-up migrate-down migrate-create \
	image-build compose-up compose-up-infra compose-down clean

help:
	@echo "Доступные команды:"
	@echo "  make build          Собрать бинарники API и consumer"
	@echo "  make run            Запустить API"
	@echo "  make run-consumer   Запустить Kafka consumer"
	@echo "  make test           Выполнить go vet и go test"
	@echo "  make lint           Запустить golangci-lint"
	@echo "  make fmt            Отформатировать Go-код"
	@echo "  make coverage       Посчитать общее покрытие тестами"
	@echo "  make image-build    Собрать Docker-образы API, consumer и migrator"
	@echo "  make migrate        Применить все новые миграции"
	@echo "  make migrate-status Показать статус миграций goose"
	@echo "  make migrate-down   Откатить последнюю миграцию"
	@echo "  make compose-up     Поднять весь стек через Docker Compose"
	@echo "  make compose-up-infra Поднять только PostgreSQL, Redis и Kafka"
	@echo "  make compose-down   Остановить Docker-сервисы"
	@echo "  make clean          Удалить собранные бинарники"

build: build-api build-consumer

build-api:
	@mkdir -p $(BIN_DIR)
	GOCACHE=$(GO_CACHE) go build -o $(BIN_DIR)/$(APP_NAME) $(API_CMD)

build-consumer:
	@mkdir -p $(BIN_DIR)
	GOCACHE=$(GO_CACHE) go build -o $(BIN_DIR)/$(APP_NAME)-consumer $(CONSUMER_CMD)

run:
	go run $(API_CMD)

run-consumer:
	go run $(CONSUMER_CMD)

test:
	GOCACHE=$(GO_CACHE) go vet ./...
	GOCACHE=$(GO_CACHE) go test ./...

lint:
	GOCACHE=$(GO_CACHE) GOLANGCI_LINT_CACHE=$(LINT_CACHE) golangci-lint run $(LINT_PACKAGES)

fmt:
	go fmt ./...

coverage:
	GOCACHE=$(GO_CACHE) go test ./... -coverprofile=$(COVERAGE_FILE)
	go tool cover -func=$(COVERAGE_FILE) | tail -n 1

image-build:
	docker compose build api consumer migrate

migrate: migrate-up

migrate-status:
	GOOSE_DRIVER=$(GOOSE_DRIVER) GOOSE_DBSTRING='$(GOOSE_DBSTRING)' $(GOOSE) -dir $(MIGRATIONS_DIR) status

migrate-up:
	GOOSE_DRIVER=$(GOOSE_DRIVER) GOOSE_DBSTRING='$(GOOSE_DBSTRING)' $(GOOSE) -dir $(MIGRATIONS_DIR) up

migrate-down:
	GOOSE_DRIVER=$(GOOSE_DRIVER) GOOSE_DBSTRING='$(GOOSE_DBSTRING)' $(GOOSE) -dir $(MIGRATIONS_DIR) down

migrate-create:
	@test -n "$(name)" || (echo "usage: make migrate-create name=add_orders_index" && exit 1)
	$(GOOSE) -dir $(MIGRATIONS_DIR) -s create $(name) sql

compose-up:
	docker compose up -d

compose-up-infra:
	docker compose up -d postgres redis zookeeper kafka kafka-init

compose-down:
	docker compose down

clean:
	rm -rf $(BIN_DIR)
