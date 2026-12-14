.PHONY: build-local up up-build down down-build logs logs-build config config-build test build check-sensitive

COMPOSE = docker compose -f docker-compose.yml
COMPOSE_BUILD = $(COMPOSE) -f docker-compose.build.yml

build-local:
	cd frontend && npm ci && npm run build
	mkdir -p build
	cd backend && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o ../build/xtesla ./cmd/server

up: build-local
	$(COMPOSE) up -d --build

up-build:
	$(COMPOSE_BUILD) up -d --build

down:
	$(COMPOSE) down --remove-orphans

down-build:
	$(COMPOSE_BUILD) down --remove-orphans

logs:
	$(COMPOSE) logs -f --tail=100

logs-build:
	$(COMPOSE_BUILD) logs -f --tail=100

config:
	$(COMPOSE) config

config-build:
	$(COMPOSE_BUILD) config

test:
	cd backend && go test ./...

build:
	cd frontend && npm run build
	cd backend && go build ./...

check-sensitive:
	./scripts/check-sensitive.sh
