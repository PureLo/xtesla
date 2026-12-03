.PHONY: build-local up down logs config test build

build-local:
	cd frontend && npm ci && npm run build
	mkdir -p build
	cd backend && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o ../build/xtesla ./cmd/server

up: build-local
	docker compose -f docker-compose.mobile-web.yml up -d --build

down:
	docker compose -f docker-compose.mobile-web.yml down

logs:
	docker compose -f docker-compose.mobile-web.yml logs -f --tail=100

config:
	docker compose -f docker-compose.mobile-web.yml config

test:
	cd backend && go test ./...

build:
	cd frontend && npm run build
	cd backend && go build ./...
