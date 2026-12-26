.PHONY: dev-deps dev-down run build test test-integration vet docker-up docker-down

dev-deps:
	docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d postgres redis

dev-down:
	docker compose -f docker-compose.yml -f docker-compose.dev.yml down

run:
	go run ./cmd/api

build:
	go build -o bin/portfolio-hub ./cmd/api

test:
	go test -race -v ./...

test-integration:
	go test -race -tags=integration -v ./internal/integration/...

vet:
	go vet ./...

docker-up:
	docker compose up -d --build

docker-down:
	docker compose down
