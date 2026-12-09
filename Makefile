.PHONY: all fmt lint test vuln tidy-check ci up dev down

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
