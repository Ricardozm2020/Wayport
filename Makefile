VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.PHONY: build test lint run
build:
	go build -ldflags "-s -w -X main.version=$(VERSION)" -o bin/wayport ./cmd/wayport

test:
	go test -race ./...

lint:
	gofmt -l . | (! grep .) && go vet ./...

run: build
	./bin/wayport -config examples/wayport.yaml
