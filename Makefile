.PHONY: dev db-up db-down db-reset build image test deploy-pi web web-dev fmt vet clean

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

## web: build the React app into the Go package that embeds it
web:
	cd web && npm install --silent && npm run build
	@touch internal/webui/dist/.gitkeep   # emptyOutDir removes it; //go:embed needs the dir

## web-dev: Vite dev server with hot reload, proxying /api to the Go server
web-dev:
	cd web && npm run dev

## build: compile the binary to ./bin (frontend included)
build: web
	go build -o bin/pocd ./cmd/pocd

## image: build the deployable container image
image:
	docker build -t pocd:local .

fmt:
	go fmt ./...

vet:
	go vet ./...

## test: run the suite (database tests skip unless TEST_DATABASE_URL is set)
test: db-up
	@docker compose exec -T db psql -U postgres -d postgres \
		-c 'DROP DATABASE IF EXISTS pocd_test;' -c 'CREATE DATABASE pocd_test;' >/dev/null
	@# -p 1: the store and httpapi suites truncate the same test database, so
	@# parallel package execution races. Serial costs ~2s and cannot flake.
	TEST_DATABASE_URL=postgres://postgres:dev@localhost:5432/pocd_test?sslmode=disable go test -p 1 ./...

## deploy-pi: sync source to the development box and rebuild there
deploy-pi:
	rsync -az --delete \
		--exclude '.git/' --exclude '*.xlsm' --exclude 'bin/' --exclude '.cursor/' \
		--exclude 'deploy/pi/.env' \
		./ dan@nexus:~/poc-toolset/
	ssh dan@nexus 'cd ~/poc-toolset/deploy/pi && docker compose up -d --build'

clean:
	rm -rf bin/
