APP := emailgpt
PKG := ./...
GO_VERSION ?= 1.26.4
GOTOOLCHAIN ?= go$(GO_VERSION)
TEST_FLAGS ?= -race -cover
GOSEC ?= gosec
GOVULNCHECK ?= govulncheck
GOLANGCI_LINT ?= golangci-lint

export GOTOOLCHAIN

.PHONY: all build build-all test test-fast lint fmt fmt-check vet gosec vulncheck security security-check security-report install-tools ci clean run snapshot release doctor

all: fmt vet test build
ci: fmt-check vet test lint security-check build-all

build:
	go build -o bin/$(APP) ./cmd/emailgpt

build-all:
	go build $(PKG)

test:
	go test $(TEST_FLAGS) $(PKG)

test-fast:
	go test $(PKG)

fmt:
	go fmt $(PKG)

fmt-check:
	@test -z "$$(gofmt -l $$(find . -name '*.go' -not -path './vendor/*'))"

vet:
	go vet $(PKG)

lint:
	$(GOLANGCI_LINT) run ./...

gosec:
	$(GOSEC) ./...

vulncheck:
	$(GOVULNCHECK) ./...

security security-check: gosec vulncheck

security-report:
	-$(GOSEC) ./...
	-$(GOVULNCHECK) ./...

install-tools:
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
	go install github.com/securego/gosec/v2/cmd/gosec@latest
	go install golang.org/x/vuln/cmd/govulncheck@latest

run:
	go run ./cmd/emailgpt run

doctor:
	go run ./cmd/emailgpt doctor

snapshot:
	goreleaser release --snapshot --clean

release:
	goreleaser release --clean

clean:
	rm -rf bin dist
