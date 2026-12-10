#!/usr/bin/env bash
set -euo pipefail
export CGO_ENABLED=0
go build ./cmd/...
