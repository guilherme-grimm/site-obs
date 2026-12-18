.PHONY: all fmt lint test vuln tidy-check ci generate proto-lint migration up dev down

all: fmt lint test

fmt:
	golangci-lint fmt

lint:
	golangci-lint run

test:
	go test -race -count=1 -shuffle=on ./...

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

tidy-check:
	go mod tidy -diff

ci: tidy-check lint test vuln

up:
	docker compose up -d --build --wait

dev:
	docker compose -f compose.yaml -f compose.dev.yaml up -d --build --wait postgres otel-collector tempo victoriametrics victorialogs grafana

down:
	docker compose -f compose.yaml -f compose.dev.yaml down

generate:
	buf generate

proto-lint: generate
	buf lint
	buf format --diff --exit-code

migration:
	@test -n "$(name)" || (echo "usage: make migration name=<snake_case>" && exit 1)
	@mkdir -p migrations
	@f=migrations/$$(date -u +%Y%m%d%H%M%S)_$(name).sql; printf -- "-- +goose Up\n\n-- +goose Down\n" > $$f; echo $$f
