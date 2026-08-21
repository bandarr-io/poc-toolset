.PHONY: dev db-up db-down build image test fmt vet clean

DATABASE_URL ?= postgres://postgres:dev@localhost:5432/pocd?sslmode=disable
export DATABASE_URL

## dev: run the server locally against the Docker Postgres
dev: db-up
	go run ./cmd/pocd

## db-up: start local Postgres
db-up:
	docker compose up -d db

## db-down: stop local Postgres (keeps data)
db-down:
	docker compose down

## db-reset: stop local Postgres and delete its data
db-reset:
	docker compose down -v

## build: compile the binary to ./bin
build:
	go build -o bin/pocd ./cmd/pocd

## image: build the deployable container image
image:
	docker build -t pocd:local .

fmt:
	go fmt ./...

vet:
	go vet ./...

test:
	go test ./...

clean:
	rm -rf bin/
