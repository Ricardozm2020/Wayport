# Contributing

Thanks for your interest in Wayport! Issues and pull requests are welcome, in English or Chinese.

- Run `make lint test` before opening a PR; CI runs gofmt, go vet and `go test -race`.
- New adapters are the most useful contributions. Follow [docs/architecture.md](docs/architecture.md) and include `httptest`-based tests.
- Keep PRs focused; open an issue first for larger changes.
