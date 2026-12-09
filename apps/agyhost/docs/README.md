# Documentation Index

## Start Here

- [User Manual](manual/00-overview.md) — Read first for a 30-second overview of what the app is, who it's for, and who it's not for.
- [Quick Install Guide](manual/01-install.md) — Archive install, installer when available, checksum verification.
- [First Run Guide](manual/02-first-run.md) — Tray icon, colours, data dir, fail-closed posture, opening each page.
- [Deep Technical User Guide](USER-GUIDE.md) — Config reference, tier table, audit-chain explanation, CLI reference, safety invariants.

## Manual Table of Contents

| Section | Title |
|---|---|
| `manual/00-overview.md` | What it is, who it's for / not for |
| `manual/01-install.md` | Windows 10/11, x64 vs ARM64, verify checksums, install from zip, install from installer when available |
| `manual/02-first-run.md` | Tray icon + colours, first-run data dir, default fail-closed posture, how to open each page |
| `manual/03-chat.md` | Chat against local LLMs, model picker, history, offline mode |
| `manual/04-integrations.md` | Magpie/Ollama/LM Studio/TaskOS setup, radar, refresh, latency, TaskOS facts |
| `manual/05-approvals.md` | Tiers 0–4, typed CONFIRM, kill switch two-step, audit chain |
| `manual/06-reports.md` | 9-section markdown report, schedule, jitter, cards, copy/download/refresh |
| `manual/07-settings-and-config.md` | config.json reference, normalization rules, chat-history path, toast env var |
| `manual/08-troubleshooting.md` | Expanded from README table, log locations, diagnostic steps |
| `manual/09-uninstall.md` | Archive vs installer uninstall, data left behind |
| `manual/10-faq.md` | Why not ChatGPT? Is my data uploaded? What is a tier/nonce/plan hash? How do I backup? Does it slow my PC? |
| `manual/11-glossary.md` | Tier, plan hash, nonce, kill switch, mesh, SBOM, cosign, TaskOS, Magpie |
| `manual/12-privacy-and-data.md` | Exactly what is stored where, what never leaves the machine, egress deny |

## Deep Technical User Guide

- `docs/USER-GUIDE.md` — Config reference, tier table, audit-chain explanation, CLI reference, safety invariants
- `docs/README.md` — Index linking to the above
- `docs/product/README.md` — Product brief: positioning, target segments, safety model as differentiator
- `docs/api/README.md` — HTTP surface reference
- `docs/architecture/README.md` — System design and boundaries
- `docs/deployment/README.md` — Install, packaging, service mode
- `docs/production-release-evidence.md` — Verification trail
- `CHANGELOG.md` — Release history
- `CONTRIBUTING.md` — Development workflow
- `SECURITY.md` — Vulnerability reporting

## Release Assets

- v1.3.0 release: `windows_amd64.zip` + `windows_arm64.zip` + `checksums.txt` + `checksums.txt.sigstore.json` + SBOMs
- Release blog/body positioning text and QUICKSTART.txt are maintained by release-hardener
- Installer `.exe` is NOT published in v1.3.0 (Windows signing secrets absent); install from verified archive instead
