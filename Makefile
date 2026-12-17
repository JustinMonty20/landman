VERIFY_GOALS := test all check check-go check-source check-scripts check-fuzz check-db check-ui check-browser
VERIFY_GOALS += check-types check-ui-fast check-migrations check-ci check-plan check-paths watch check-lint check-lint-fast check-standards check-standards-watch
ifneq ($(filter $(VERIFY_GOALS),$(MAKECMDGOALS)),)
override export GOENV := off
override export GOWORK := off
override export GOFLAGS :=
ifneq ($(filter-out $(VERIFY_GOALS),$(MAKECMDGOALS)),)
$(error Run verification separately from application commands)
endif
else
-include .env
export
endif

# Go parameters
GOCMD=go
GOBUILD=$(GOCMD) build
GOCLEAN=$(GOCMD) clean
GOGET=$(GOCMD) get
BINARY_NAME=landman
BINARY_UNIX=$(BINARY_NAME)_unix
MIGRATIONS_PATH=./db/migrations
DB_BOOTSTRAP_PATH=./db/bootstrap/create_database.sql
DOCKER ?= docker
DB_CONTAINER ?= landman-postgis
GOOSE_IMAGE ?= golang:1.26-alpine
GOOSE_VERSION ?= v3.30.0
GOOSE_CMD = $(DOCKER) run --rm --network container:$(DB_CONTAINER) -v "$(CURDIR)/$(MIGRATIONS_PATH):/migrations" -e GOOSE_DRIVER=postgres -e GOOSE_DBSTRING="$(DATABASE_URL)" -e GOCACHE=/tmp/.cache/go-build -e GOMODCACHE=/tmp/pkg/mod -e GOBIN=/tmp/bin -u "$$(id -u):$$(id -g)" $(GOOSE_IMAGE) sh -c 'go install github.com/pressly/goose/v3/cmd/goose@$(GOOSE_VERSION) >/dev/null 2>&1 && /tmp/bin/goose -dir /migrations "$$@"' goose

.PHONY: all build test clean run api deps db-create db-drop migrate-up migrate-down migrate-create migrate-version migrate-status check-db-container check-postgres-url check-database-url help

all: test build

build: ## Build the binary
	$(GOBUILD) -o $(BINARY_NAME) -v ./cmd/landman

.PHONY: $(VERIFY_GOALS)

test: ## Run the Go race tests with loopback networking only
	python3 scripts/verification/go_checks.py test

check: check-scripts check-source check-paths check-lint-fast check-standards ## Run fast repository checks

check-paths: ## Check path selection and product test assignments
	node --test .pi/extensions/path-verification/path-verification.test.mjs scripts/verification/paths.test.mjs

check-plan: ## List the checks for this branch and worktree
	node scripts/verification/paths.mjs

watch: ## Repeat fast checks after file changes
	node scripts/verification/paths.mjs --watch

check-lint-fast check-lint:
	base=$$(node scripts/verification/paths.mjs --base) && \
		python3 scripts/verification/lint.py --base "$$base" $(if $(filter check-lint-fast,$@),--fast)

check-standards-watch check-standards: ## Compare Go error handling and resource checks with the PR base
	base=$$(node scripts/verification/paths.mjs --base) && \
		python3 scripts/verification/standards.py --base "$$base" $(if $(filter check-standards-watch,$@),--watch-cache "$$STANDARDS_WATCH_CACHE")

check-types: ## Reject new unsafe TypeScript calls and unhandled promises
	cd ui && node scripts/check-types.mjs

check-ci: check-scripts check-paths check-lint check-standards check-go check-db check-ui check-browser ## Run local CI checks

check-migrations:
	python3 .github/scripts/check-migration-versions.py

check-scripts: check-migrations ## Check migration versions and verification scripts
	python3 -m unittest discover -s .github/scripts -p 'test_*.py'
	bash .github/scripts/check-pr-naming_test.sh

check-source: ## Check Go format and run vet
	python3 scripts/verification/go_checks.py format
	go vet ./...

check-go: check-source ## Run Go analysis and the race tests
	go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
	$(MAKE) -f Makefile test

check-ui-fast: check-types
	cd ui && npm run lint

check-ui: check-types ## Check the browser source, tests, and production build
	cd ui && npm run check && npm run lint && npm test && npm run build

check-browser: ## Test desktop and tablet on a private preview
	cd ui && { \
		if test -d node_modules/playwright-core/.local-browsers; then export PLAYWRIGHT_BROWSERS_PATH=0; fi; \
		npm run test:e2e; \
	}

check-db: ## Run the PostgreSQL matrix with disposable Docker databases
	python3 scripts/verification/postgres.py

check-fuzz: ## Exercise each Go fuzz target for ten seconds
	python3 scripts/verification/go_checks.py fuzz

clean: ## Remove build artifacts
	$(GOCLEAN)
	rm -f $(BINARY_NAME)
	rm -f $(BINARY_UNIX)

api: ## Run the local application API with server-only settings from .env
	$(GOCMD) run ./cmd/api

run: ## Run the application
	$(GOBUILD) -o $(BINARY_NAME) -v ./cmd/landman
	./$(BINARY_NAME)

deps: ## Get dependencies
	$(GOGET) -u github.com/tidwall/gjson

check-db-container:
	@if ! $(DOCKER) inspect $(DB_CONTAINER) >/dev/null 2>&1; then \
		echo "DB container '$(DB_CONTAINER)' was not found."; \
		echo "Set DB_CONTAINER in .env to your running PostGIS container name."; \
		echo "Example: DB_CONTAINER=my-postgis"; \
		exit 1; \
	fi

check-postgres-url:
	@if [ -z "$(POSTGRES_URL)" ]; then \
		echo "POSTGRES_URL is not set. Example:"; \
		echo "  POSTGRES_URL='postgres://user:password@localhost:5432/postgres?sslmode=disable'"; \
		exit 1; \
	fi

check-database-url:
	@if [ -z "$(DATABASE_URL)" ]; then \
		echo "DATABASE_URL is not set. Example:"; \
		echo "  DATABASE_URL='postgres://user:password@localhost:5432/landman?sslmode=disable'"; \
		exit 1; \
	fi

db-create: check-db-container check-postgres-url ## Create the landman database if it does not exist using docker exec psql
	$(DOCKER) exec -i $(DB_CONTAINER) psql "$(POSTGRES_URL)" -f /dev/stdin < $(DB_BOOTSTRAP_PATH)

db-drop: check-db-container check-postgres-url ## Drop the local landman database after terminating active connections
	$(DOCKER) exec -i $(DB_CONTAINER) psql "$(POSTGRES_URL)" -v ON_ERROR_STOP=1 -c "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = 'landman' AND pid <> pg_backend_pid();" -c "DROP DATABASE IF EXISTS landman;"

migrate-up: check-db-container check-database-url ## Run pending SQL migrations with Dockerized goose
	$(GOOSE_CMD) up

migrate-down: check-db-container check-database-url ## Roll back the latest SQL migration with Dockerized goose
	$(GOOSE_CMD) down

migrate-version: check-db-container check-database-url ## Show the current goose migration version
	$(GOOSE_CMD) version

migrate-status: check-db-container check-database-url ## Show goose migration status
	$(GOOSE_CMD) status

migrate-create: check-db-container ## Create a new goose SQL migration: make migrate-create name=create_users
	@if [ -z "$(name)" ]; then \
		echo "Migration name is required. Example:"; \
		echo "  make migrate-create name=create_users"; \
		exit 1; \
	fi
	$(GOOSE_CMD) create $(name) sql

# Auto-documented help (from https://marmelab.com/blog/2016/02/29/auto-documented-makefile.html)
help:
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-30s\033[0m %s\n", $$1, $$2}'

.DEFAULT_GOAL := help
