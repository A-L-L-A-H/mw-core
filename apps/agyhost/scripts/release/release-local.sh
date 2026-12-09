#!/usr/bin/env bash
set -euo pipefail
bash scripts/build/build.sh
bash scripts/sbom/sbom.sh
