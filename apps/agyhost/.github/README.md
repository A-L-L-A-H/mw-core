# AGY Host CI

Continuous integration for Go 1.27 on Linux and Windows.

## Required checks

- gofmt
- go vet
- go test with race and coverage
- gitleaks
- action pinning check
- commitlint

## Conventions

- Runtime dependencies are native Go modules only.
- Node is used only for commitlint in CI.
- Windows builds use `CGO_ENABLED=0`.
