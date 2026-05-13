MODULE := github.com/0xLeo258/CLI-A2A-Adapter
BINARY := adapter
IMAGE  := ghcr.io/0xleo258/cli-a2a-adapter

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build run test lint docker clean

build:
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/adapter

run: build
	./bin/$(BINARY)

test:
	go test ./... -v -race

lint:
	golangci-lint run ./...

docker:
	docker build -t $(IMAGE):$(VERSION) -t $(IMAGE):latest .

clean:
	rm -rf bin/

tidy:
	go mod tidy

.PHONY: help
help:
	@echo "Usage:"
	@echo "  make build   - Build the adapter binary"
	@echo "  make run     - Build and run locally"
	@echo "  make test    - Run tests"
	@echo "  make lint    - Run linter"
	@echo "  make docker  - Build Docker image"
	@echo "  make tidy    - Tidy go modules"
