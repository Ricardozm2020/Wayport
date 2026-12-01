VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.PHONY: build web test lint run demo
web:
	cd web && pnpm install --frozen-lockfile && pnpm build

build:
	go build -ldflags "-s -w -X main.version=$(VERSION)" -o bin/wayport ./cmd/wayport

test:
	go test -race ./...

lint:
	gofmt -l . | (! grep .) && go vet ./...

run: build
	./bin/wayport -config examples/wayport.yaml

demo: build
	./bin/wayport -demo
