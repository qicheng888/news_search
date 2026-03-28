GO ?= /usr/local/go/bin/go
APP_CONFIG ?= ./configs/app.yaml

.PHONY: tidy run-api run-crawler run-ranker run-crawlerd run-rankerd build-backend build-frontend build

tidy:
	GOCACHE=/tmp/go-build GOMODCACHE=/tmp/go-mod-cache $(GO) mod tidy

run-api:
	APP_CONFIG=$(APP_CONFIG) $(GO) run ./cmd/api

run-crawler:
	APP_CONFIG=$(APP_CONFIG) $(GO) run ./cmd/crawler

run-ranker:
	APP_CONFIG=$(APP_CONFIG) $(GO) run ./cmd/ranker

run-crawlerd:
	APP_CONFIG=$(APP_CONFIG) $(GO) run ./cmd/crawlerd

run-rankerd:
	APP_CONFIG=$(APP_CONFIG) $(GO) run ./cmd/rankerd

build-backend:
	$(GO) build ./...

build-frontend:
	cd frontend && npm run build

build: build-backend build-frontend
