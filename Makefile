.PHONY: all fmt lint test vuln tidy-check ci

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
