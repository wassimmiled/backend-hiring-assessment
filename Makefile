# Go is not required locally: every target runs in a container. Use GO=go to run with a local toolchain.
GO_IMAGE   ?= golang:1.26
LINT_IMAGE ?= golangci/golangci-lint:latest
DOCKER_RUN  = docker run --rm -v "$(CURDIR)":/app -v gocache:/go -w /app

.PHONY: help test race cover lint vuln fmt up down test-integration loadtest

help: ## List the targets
	@grep -E '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-18s %s\n", $$1, $$2}'

test: ## Run the unit tests
	$(DOCKER_RUN) $(GO_IMAGE) go test ./...

race: ## Run the unit tests with the race detector
	$(DOCKER_RUN) $(GO_IMAGE) go test -race -count=1 ./...

cover: ## Check that the unit tests cover at least 85% of the statements
	$(DOCKER_RUN) $(GO_IMAGE) ./scripts/coverage.sh

lint: ## Run golangci-lint
	$(DOCKER_RUN) -v golangci-cache:/root/.cache $(LINT_IMAGE) golangci-lint run --build-tags integration ./...

vuln: ## Scan the dependencies and the standard library for known vulnerabilities
	$(DOCKER_RUN) $(GO_IMAGE) sh -c 'go install golang.org/x/vuln/cmd/govulncheck@latest && govulncheck ./...'

fmt: ## Format the code
	$(DOCKER_RUN) $(GO_IMAGE) gofmt -w ads common users

up: ## Start the stack (API on :8080, docs on /docs)
	docker compose up -d --build

down: ## Stop the stack and delete its data
	docker compose down -v

test-integration: ## Run the integration tests against a real PostgreSQL
	docker compose up -d --build --wait ads-database
	docker run --rm --network $$(docker compose ps -q ads-database | xargs docker inspect -f '{{range $$k,$$v := .NetworkSettings.Networks}}{{$$k}}{{end}}') \
		-v "$(CURDIR)":/app -v gocache:/go -w /app \
		-e TEST_DATABASE_URL='postgres://ads:ads@ads-database:5432/ads?sslmode=disable' \
		$(GO_IMAGE) go test -tags integration -race -count=1 ./ads/internal/cmd/ads-api/integration/...
	docker compose down -v

loadtest: ## Run a short k6 load test against the stack (rate limit off)
	RATE_LIMIT_RPS=0 docker compose up -d --build --wait
	docker run --rm --network host -v "$(CURDIR)/loadtest":/scripts grafana/k6 run /scripts/ads.js
