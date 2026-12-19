.PHONY: up down build logs ps migrate-up migrate-down seed seed-loadtest loadtest loadtest-webhook test clean

-include .env
export

POSTGRES_PORT ?= 5432
POSTGRES_USER ?= siakad_admin
POSTGRES_PASSWORD ?= siakad_admin_secret
POSTGRES_DB ?= siakadcore
DB_APP_USER ?= siakad_app_user
DB_APP_PASSWORD ?= siakad_app_secret

DB_ADMIN_URL ?= postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@localhost:$(POSTGRES_PORT)/$(POSTGRES_DB)?sslmode=disable
DB_APP_URL   ?= postgres://$(DB_APP_USER):$(DB_APP_PASSWORD)@localhost:$(POSTGRES_PORT)/$(POSTGRES_DB)?sslmode=disable

up:
	docker compose up -d --build

down:
	docker compose down

clean:
	docker compose down -v

build:
	docker compose build

ps:
	docker compose ps

logs:
	docker compose logs -f

migrate-up:
	docker compose run --rm --no-deps bootstrap migrate up

migrate-down:
	docker compose run --rm --no-deps bootstrap migrate down 1

seed:
	docker compose run --rm --no-deps bootstrap seed

seed-loadtest:
	docker compose run --rm --no-deps -v "$(CURDIR)/loadtest:/loadtest" -e LOADTEST_OUT_PATH=/loadtest/tokens.json bootstrap seed-loadtest

loadtest: seed-loadtest
	docker run --rm --network siakadcore_default -v "$(CURDIR)/loadtest:/scripts:ro" grafana/k6 run /scripts/krs_race.js

loadtest-webhook: seed-loadtest
	docker run --rm --network siakadcore_default -v "$(CURDIR)/loadtest:/scripts:ro" grafana/k6 run /scripts/webhook_idempotency.js

test:
	cd backend && DATABASE_URL="$(DB_APP_URL)" DATABASE_ADMIN_URL="$(DB_ADMIN_URL)" go test -v ./...
