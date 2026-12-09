VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS  = -s -w -X main.version=$(VERSION)

.PHONY: build install run test cover lint vuln guard check snapshot clean

build: ## build ./agentalaya
	CGO_ENABLED=0 go build -trimpath -ldflags '$(LDFLAGS)' -o agentalaya ./cmd/agentalaya

install: ## install into $GOPATH/bin
	CGO_ENABLED=0 go install -trimpath -ldflags '$(LDFLAGS)' ./cmd/agentalaya

run: build
	./agentalaya

test:
	go test -race ./...

cover:
	go test -race -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -1

lint:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 run ./...

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

guard:
	./scripts/guard.sh

check: lint test guard vuln ## everything CI runs

snapshot: ## build release archives locally without publishing
	go run github.com/goreleaser/goreleaser/v2@v2.20.5 release --snapshot --clean

clean:
	rm -rf agentalaya dist coverage.out
