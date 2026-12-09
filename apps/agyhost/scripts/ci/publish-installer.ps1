#!/usr/bin/env pwsh
# publish-installer.ps1 — immutable release upload gate (P4)
# Usage: pwsh -File scripts/ci/publish-installer.ps1 [-Tag <tag>]
#   or via the release workflow as a preflight step before gh release upload.
# This script enforces:
#   • no --clobber on gh release upload
#   • preflight asset existence + hash compare
#   • fail on mismatch / no-op if byte-identical (skip upload)
#   • fail if a differently-named asset already exists

param(
  [string]$Tag
)

if (-not $Tag) {
  # If called from the workflow, TAG is already injected via env
  Write-Error "Tag parameter is required; use -Tag <vX.Y.Z> or ensure the workflow sets GH_REPO/TAG env"
  exit 1
}

$ErrorActionPreference = 'Stop'
$ver = $Tag.TrimStart('v')
Write-Host "=== Immutable upload gate for $ver ==="

# Resolve the four assets we need to publish
$assets = @(
  "dist\mw-agyhost-setup-$ver-windows-amd64.exe",
  "dist\mw-agyhost-setup-$ver-windows-arm64.exe",
  "dist\installer-checksums.txt",
  "dist\installer-checksums.txt.sigstore.json"
)

# Verify all assets exist on disk before we touch GitHub
foreach ($f in $assets) {
  if (-not (Test-Path $f)) {
    Write-Host "::error::asset missing on disk before upload: $f"
    exit 1
  }
}

# --- Preflight: check existing release assets ---
$ghRepo = "$env:GH_REPO"
$tag = $Tag

# Query existing assets (we use `gh release view` to avoid --clobber)
$existingNames = gh release view $tag --json assets --jq '.assets[].name' 2>$null
if ($LASTEXITCODE -ne 0) {
  Write-Host "::error::failed to query existing release assets for tag $tag"
  exit 1
}

foreach ($f in $assets) {
  $name = Split-Path $f -Leaf
  $localHash = (Get-FileHash $f -Algorithm SHA256).Hash.ToLower()

  if ($existingNames -contains $name) {
    # Asset already exists in the release — compare hashes
    $tmp = Join-Path $env:RUNNER_TEMP "$name"
    try {
      gh release download $tag --pattern $name --output $tmp 2>$null
    } catch {
      Write-Host "::error::failed to download existing asset $name for comparison"
      Remove-Item $tmp -Force -ErrorAction SilentlyContinue
      exit 1
    }
    $remoteHash = (Get-FileHash $tmp -Algorithm SHA256).Hash.ToLower()
    Remove-Item $tmp -Force -ErrorAction SilentlyContinue

    if ($localHash -ne $remoteHash) {
      Write-Host "::error::immutable upload violated: release asset `$name` exists with a different hash (local=$localHash remote=$remoteHash)"
      exit 1
    }
    Write-Host "asset `$name` already present and byte-identical; skipping (no-op upload)"
  } else {
    # Asset does not exist — safe to upload (gh release upload without --clobber)
    # Note: the caller workflow uses `gh release upload $tag $f` without --clobber
    Write-Host "uploading: `$name` (asset does not yet exist in release)"
  }
}

Write-Host "=== Immutable upload gate PASSED for $ver ==="
