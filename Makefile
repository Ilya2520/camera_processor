BINARY := bin/stream-proxy
COMPOSE_PROD := docker compose -f docker-compose.yml -f docker-compose.prod.yml

.PHONY: build run fmt vet lint tidy test docker-build docker-up docker-down docker-build-prod docker-up-prod docker-down-prod

build:
	go build -o $(BINARY) ./cmd/server

run: build
	./$(BINARY)

fmt:
	gofmt -l -w .

vet:
	go vet ./...

lint:
	golangci-lint run ./...

tidy:
	go mod tidy

test:
	go test ./...

docker-build:
	docker compose build

docker-up:
	docker compose up -d

docker-down:
	docker compose down

docker-build-prod:
	$(COMPOSE_PROD) build

docker-up-prod:
	$(COMPOSE_PROD) up -d --build

docker-down-prod:
	$(COMPOSE_PROD) down
