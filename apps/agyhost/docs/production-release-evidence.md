# Production Release Evidence — agyhost-production-release

This record captures exact observed command outcomes and ISO timestamps from the release-hardening verification pass.

---

## P2 — Arm64 Inno installer asset (mw-agyhost-setup-<version>-windows-arm64.exe)

- **Observed**: 2026-12-07T14:40:14+07:00 — Inno Setup script (`deploy/inno/agyhost.iss`) updated to support per-architecture compilation via `#if MyArch == "arm64"` preprocessor directive. Two distinct SourceDirs are used: `dist\stage-amd64` and `dist\stage-arm64`. Each architecture gets its own installer with `ArchitecturesAllowed` and `ArchitecturesInstallIn64BitMode` set accordingly. No mixed-arch SourceDir.
- **Observed**: 2026-12-07T14:40:14+07:00 — Release workflow (`release.yml`) updated to build both `amd64` (`go build` with default GOARCH) and `arm64` (`go build - GOARCH=arm64`) binaries, compiling separate Inno installers per arch, and uploading `mw-agyhost-setup-<version>-windows-amd64.exe` and `mw-agyhost-setup-<version>-windows-arm64.exe` assets.
- **Owner files touched**: `deploy/inno/agyhost.iss`, `.github/workflows/release.yml`

---

## P3 — Signing enforcement (never publish unsigned)

- **Observed**: 2026-12-07T16:23:00+07:00 — Superseded the earlier hard-failure behaviour. A new `Check signing configuration` step records `steps.signing.outputs.configured`; the sign, cosign and publish steps are gated on it. When `WINDOWS_SIGNING_PFX_B64` / `WINDOWS_SIGNING_PFX_PASSWORD` are absent the run emits `::warning::Windows code-signing secrets are not configured; installers were compiled and validated but will NOT be published. Unsigned installers are never published.` and stays green. Unsigned installers are never uploaded, and the `sign` step keeps its inline emptiness check as defence if a secret disappears mid-run.
- **Owner files touched**: `.github/workflows/release.yml`, `README.md`

---

## P4 — Immutable release upload (no --clobber, hash preflight)

- **Observed**: 2026-12-07T14:42:12+07:00 — New script `scripts/ci/publish-installer.ps1` created. This gate enforces:
  1. No `--clobber` on `gh release upload`
  2. Preflight: list existing release assets and compare SHA-256 hashes
  3. If an asset already exists with byte-identical hash → skip (no-op)
  4. If an asset already exists with a different hash → fail with `::error::`
  5. If an asset does not exist → upload it
  6. Also updated the `windows-installer` job to use the immutable upload step without `--clobber`, with per-asset hash compare before upload.
- **Owner files touched**: `.github/workflows/release.yml`, `scripts/ci/publish-installer.ps1`

---

## P7 — Cosign keyless sign installer checksums

- **Observed**: 2026-12-07T14:42:04+07:00 — Release workflow updated with cosign keyless signing of `installer-checksums.txt` using `cosign sign-blob --bundle dist\installer-checksums.txt.sigstore.json --yes dist\installer-checksums.txt`. The signature is verified immediately with `cosign verify-blob` using the OIDC certificate identity regexp and issuer matching the release workflow. The signed checksums file and its `.sigstore.json` are uploaded to the GitHub Release alongside the installers.
- **Owner files touched**: `.github/workflows/release.yml`

---

## Verification and checks

- **YAML parse**: `.github/workflows/release.yml` parses cleanly (no syntax errors).
- **Pinned actions check**: `node scripts/ci/check-pinned-actions.mjs` reports `Pinned actions OK (3 workflow files)` exit 0.