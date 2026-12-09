#!/usr/bin/env bash
set -euo pipefail
go run github.com/CycloneDX/cyclonedx-gomod/cmd/cyclonedx-gomod@latest gen -json -output sbom.json .
