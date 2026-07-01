.PHONY: up down build logs test tidy web-dev init down-volumes

init:
	node scripts/init.mjs

up:
	node scripts/compose.mjs up -d --build

down:
	node scripts/compose.mjs down

down-volumes:
	node scripts/compose.mjs down -v

build:
	node scripts/compose.mjs build

logs:
	node scripts/compose.mjs logs -f

web-dev:
	npm --prefix web install
	npm --prefix web run dev

tidy:
	go mod tidy

test:
	go test ./...

build-go:
	go build ./...
