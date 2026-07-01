.PHONY: up down build logs migrate-auth migrate-user test tidy web-dev init

init:
	cp -n .env.example .env || true

up:
	docker compose up -d --build

down:
	docker compose down

build:
	docker compose build

logs:
	docker compose logs -f

web-dev:
	cd web && npm install && npm run dev

tidy:
	go mod tidy

test:
	go test ./...
