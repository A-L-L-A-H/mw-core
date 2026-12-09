# AGY Host Assistant

![AGY Host Assistant banner](assets/branding/banner.svg)

**Local-first Windows tray companion for keeping an eye on your PC and your local AI tools — with approvals and an audit trail before anything changes.**

[![Release](https://img.shields.io/github/v/release/A-L-L-A-H/mw-agyhost?sort=semver)](https://github.com/A-L-L-A-H/mw-agyhost/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)
[![Windows](https://img.shields.io/badge/Windows-10%2F11-0078D6?logo=windows)](https://www.microsoft.com/windows)
[![CI](https://img.shields.io/github/actions/workflow/status/A-L-L-A-H/mw-agyhost/ci.yml?branch=main&label=CI)](https://github.com/A-L-L-A-H/mw-agyhost/actions/workflows/ci.yml)

> **Status:** v1.3.0 is published. This is a local-first foundation with chat, service discovery, tiered approvals, daily reports, doctor checks, and a fail-closed safety model. Read [Known limitations](#-known-limitations) before installing.

### What it does

- **Chats with local models only** — Magpie, Ollama, or LM Studio on loopback; no cloud endpoint is configured.
- **Shows what is actually running** — a discovery radar reports local services, ports, versions, PIDs, models, and warnings.
- **Gates changes behind signed plans** — mutations use safety tiers, typed `CONFIRM`, nonce replay protection, and a two-step kill switch.
- **Writes an auditable local record** — a nine-section daily report and a hash-linked audit chain you can verify with `agy-hostctl doctor`.

### Why not just run ChatGPT or Ollama locally?

A local LLM answers prompts. AGY Host is the supervisory layer around the machine and the other local services: it discovers what is present, keeps chat loopback-only, redacts credentials, turns maintenance ideas into structured capability proposals, and requires explicit approval before anything mutates your PC.

### Install in one command

PowerShell, 64-bit Windows (use `arm64` instead of `amd64` on Windows ARM):

```powershell
$v='1.3.0'; $arch='amd64'; $zip="mw-agyhost_${v}_windows_${arch}.zip"; iwr "https://github.com/A-L-L-A-H/mw-agyhost/releases/download/v$v/$zip" -OutFile $zip; iwr "https://github.com/A-L-L-A-H/mw-agyhost/releases/download/v$v/checksums.txt" -OutFile checksums.txt; $h=(Get-FileHash $zip -Algorithm SHA256).Hash.ToLowerInvariant(); if (-not (Select-String -Path checksums.txt -Pattern "^$h\s+$([regex]::Escape($zip))$")) { throw 'Checksum mismatch' }; $dir="mw-agyhost-$v-$arch"; Expand-Archive $zip -DestinationPath $dir -Force; & ".\$dir\agy-host.exe"
```

### Who it is for / who it is not for

| For | Not for |
|---|---|
| Developers and power users running local LLMs who want visibility and a safety layer around the host | Cloud-only AI users who expect a remote service account |
| Privacy-conscious users who want loopback-only chat and no telemetry | Anyone looking for a “magic button” that mutates the PC without confirmation |
| Small teams evaluating a local-first host-stewardship pattern | Environments that require remote management, central policy, or an elevated Windows service |

### Trust signals

| Signal | Reality |
|---|---|
| **MIT licensed** | The source is public and permissively licensed — see [LICENSE](LICENSE). |
| **SHA256 checksums** | Every release asset is listed in `checksums.txt`. |
| **Keyless cosign signature** | `checksums.txt.sigstore.json` signs the checksum manifest through the release workflow. |
| **SBOMs** | CycloneDX and SPDX software bills of materials are published with each archive. |
| **Hash-linked audit chain** | Approval and kill-switch decisions are chained; `agy-hostctl doctor` verifies them. |
| **Fail-closed defaults** | Tier 0, mutations off, egress deny, telemetry off, and loopback-only are enforced on every config load. |
| **Loopback-only web host** | The local UI listens on `127.0.0.1` only, with host, session, CSRF, and same-origin checks. |

### Brand and UI assets

| Logo | Wordmark | Monochrome | Application icon |
|---|---|---|---|
| [![Logo](assets/branding/logo.svg)](assets/branding/logo.svg) | [![Wordmark](assets/branding/wordmark.svg)](assets/branding/wordmark.svg) | [![Monochrome logo](assets/branding/logo-mono.svg)](assets/branding/logo-mono.svg) | [![Application icon](assets/branding/icon.ico)](assets/branding/icon.ico) |

No screenshots are embedded yet because a screenshot must show the real running app, not a mockup. See the [brand specification](assets/branding/BRAND.md) for the asset inventory.

---

## Install

### Download a release

Grab the archive for your architecture from [GitHub Releases](https://github.com/A-L-L-A-H/mw-agyhost/releases/latest):

| Asset | Contents |
|---|---|
| `mw-agyhost_<version>_windows_amd64.zip` | Three binaries (`agy-host`, `agy-hostd`, `agy-hostctl`), a quick-start guide, and the banner, amd64 |
| `mw-agyhost_<version>_windows_arm64.zip` | Same archive contents, arm64 |
| `checksums.txt` | SHA-256 for every asset |
| `checksums.txt.sigstore.json` | Keyless cosign signature over the checksum file |
| `*.cdx.json`, `*.spdx.json` | CycloneDX and SPDX SBOMs per archive |

Verify before you run anything:

```powershell
# 1. Download both the archive and checksums.txt into the same folder.
# 2. Hash the archive.
Get-FileHash .\mw-agyhost_<version>_windows_amd64.zip -Algorithm SHA256

# 3. Compare the result to the matching line in checksums.txt.
Select-String -Path .\checksums.txt -Pattern "amd64.zip$"
```

<details>
<summary>Worked example — verified against v1.2.2 <code>checksums.txt</code> on 2026-12-07</summary>

```text
a983416c013ec40522dcb182bcd56e54a4091511207bed302462b319843b26af  mw-agyhost_1.2.2_windows_amd64.zip
f45e04b7efbb14b4b621fe010b776c88a5bd7fe930d15fff17bf0cba8ceaf57f  mw-agyhost_1.2.2_windows_arm64.zip
```

These values are pinned to **v1.2.2 only**. Always verify against the `checksums.txt` published with the release you actually download — never copy a hash out of this document.

</details>

Optionally confirm the signature with `cosign verify-blob`:

```powershell
cosign verify-blob `
  --bundle checksums.txt.sigstore.json `
  --certificate-identity-regexp 'https://github.com/A-L-L-A-H/mw-agyhost/.github/workflows/release.yml@refs/heads/main' `
  --certificate-oidc-issuer https://token.actions.githubusercontent.com `
  checksums.txt
```

### Installer

**No installer `.exe` is published in v1.3.0.** The Windows signing secrets are not configured, so the release workflow compiles and validates the Inno Setup script but skips installer signing and publishing; an unsigned installer is never uploaded. Install from a verified archive as shown above. When signing is configured, per-user installers are published for amd64 and arm64 under `%LOCALAPPDATA%\Programs\A-L-L-A-H\AGY Host` with `PrivilegesRequired=lowest`.

### Build from source

```powershell
$env:CGO_ENABLED = '0'
go build ./...
go test ./...
```

Produce release-shaped binaries with `-trimpath -ldflags "-s -w -H=windowsgui"` for the tray app.

---

## Binaries

| Binary | Purpose | State |
|---|---|---|
| `agy-host.exe` | Tray icon, context menu, embedded loopback WebHost | Shipped |
| `agy-hostd.exe` | Daemon entrypoint: runs the radar, scheduler, report generator, and audit log when started on its own | Shipped |
| `agy-hostctl.exe` | `doctor` (config + audit-chain check) and `mcp` capability listing | Shipped |

---

## Architecture

```text
                    ┌──────────────────────────────────┐
                    │  agy-host.exe                    │
                    │  ├── Win32 tray + context menu   │
                    │  └── WebHost 127.0.0.1:<port>    │
                    │        /chat /integrations       │
                    │        /approvals /report        │
                    │        /settings /mesh /doctor   │
                    │        CSRF + same-origin gate   │
                    └───────────────┬──────────────────┘
                                    │ in-process wiring
                    ┌───────────────▼──────────────────┐
                    │  daemon subsystems               │
                    │  ├── discovery radar             │
                    │  ├── scheduler (cron, jitter)    │
                    │  ├── report generator            │
                    │  ├── approval policy engine      │
                    │  ├── durable nonce replay store  │
                    │  └── hash-linked audit chain     │
                    └───────────────┬──────────────────┘
                                    │ loopback HTTP only
        ┌───────────────────────────┼───────────────────────────┐
        ▼                           ▼                           ▼
   Magpie :3425               TaskOS :4550               Ollama :11434
                                                        LM Studio :1234
```

The tray process hosts the UI and the daemon subsystems. The named-pipe split between `agy-host.exe` and `agy-hostd.exe` is scaffolded (`internal/ipc`) but not live, so there is no privilege boundary between tray and daemon yet.

### Where data lives

`%LOCALAPPDATA%\agy-host\`:

```text
config\config.json     configuration, schema v2 (fail-closed on load)
audit\                 hash-linked JSONL audit trail
state\                 discovery state, replay.json, kill-switch state, chat-history.jsonl
reports\               generated YYYY-MM-DD reports
quarantine\            rollback manifests
logs\                  rotating logs
```

Created on first run by `config.Migrate()`. Chat history stores session metadata only, not message text.

---

## Safety model

### Tiers

| Tier | Examples | Behaviour |
|---|---|---|
| **0 — Silent read-only** | scan, status, inventory, dry-run, hashing | Auto-approved, no UI |
| **1 — Notify** | app-owned cache/config | Recorded, no prompt |
| **2 — Explicit confirm** | temp cleanup to Recycle Bin, service restart, **kill switch** | Signed plan + typed `CONFIRM` |
| **3 — Admin + typed confirm** | registry writes, service/task change, self-update | Requires admin **and** the literal string `CONFIRM` |
| **4 — Never automatable** | boot/UEFI, drivers, Defender/firewall, credentials, ACL takeover | Permanently blocked |

### Invariants

- No wildcard deletion; no symlink, junction, or reparse-point traversal.
- No deletion from profile roots (Desktop, Documents, Downloads, cloud-sync folders).
- Mutations go to the Recycle Bin or versioned quarantine, never hard-delete.
- Batch caps: 500 files / 2 GiB per operation.
- Ambiguous path, ACL, ownership, or mount state → fail closed.
- The assistant emits structured capability proposals; it never hands free-form shell to a model.
- Approval evidence is Ed25519-signed and bound to the specific plan, requested state, and typed confirmation.
- A failed apply leaves the nonce consumed and returns an error — the caller cannot retry into a different outcome.

### Kill switch

Toggling it is a **Tier 2** action and runs in two steps:

1. **Request** — the settings page posts the desired state and receives a signed plan with an ID, plan hash, and expiry.
2. **Approve** — you type the literal string `CONFIRM` and apply. The server verifies the plan, requested state, nonce, and confirmation, then persists the change.

A bare `{active: true}` request with no plan is rejected. If the replay store is corrupt or unwritable, the endpoint returns a 5xx rather than pretending the request was a replay.

### Audit chain

`audit\audit.jsonl` is append-only and hash-linked: each entry includes the previous entry's hash. `AuditLog.Verify()` recomputes the entire chain, and `Append` refuses to extend a chain that fails verification — so a tampered log is detected rather than silently accepted. `agy-hostctl doctor` runs the verifier and exits non-zero with the failing line number.

---

## Configuration

`%LOCALAPPDATA%\agy-host\config\config.json`, schema version 2.

```json
{
  "version": 2,
  "host":       { "data_dir": "", "log_dir": "", "ui": "tray+webhost" },
  "discovery":  { "enabled": true, "interval": "5m", "allow_loopback_only": true },
  "chat":       { "default_provider": "magpie", "loopback_only": true },
  "reporting":  { "enabled": true, "local_time": "08:00", "schedule": "08:00" },
  "safety": {
    "default_tier": 0, "safety_tier": 0,
    "kill_switch": false, "allow_mutations": false,
    "egress": "deny", "telemetry": false
  }
}
```

`normalize()` runs on every load and **overrides** unsafe values rather than trusting them: tier is forced to 0, egress to `deny`, mutations to `false`, kill switch to `false`, telemetry to `false`, and discovery/chat to loopback-only. A hand-edited config that tries to widen any of these is narrowed back on the next start.

---

## Chat

- Streams the reply from the configured loopback provider token by token and can be cancelled mid-flight.
- The model picker is populated from the provider catalogue (`/api/chat/models`); providers that expose no catalogue fall back to their configured default.
- Non-loopback base URLs are rejected outright; HTTPS, userinfo, query strings, and fragments are refused.
- Sensitive paths and tokens are redacted before the prompt leaves the process.
- Session metadata is capped at 50 records and can be deleted from Settings → Chat History. Message text is not persisted.

---

## Discovery radar

Runs at startup, every `discovery.interval`, on resume/network change, and on demand.

| Target | Port | Probe |
|---|---|---|
| Magpie | 3425 | `GET /`, `GET /v1/models`, `GET /v1/magpie/mcp` |
| TaskOS | 4550 | `GET /healthz`, `/.well-known/mw-capabilities`, `/api/snapshot` |
| Ollama | 11434 | `GET /api/tags` |
| LM Studio | 1234 | `GET /v1/models` |

Warnings surfaced include: a provider bound to a non-loopback address, TaskOS port mismatch or stale PID, and a Run key present without a corresponding scheduled task.

The integrations page renders name, status, port, version, PID, owner, models, TaskOS facts, latency information, and a refresh control.

---

## Approvals

Every mutation request carries a signed dry-run plan. The approvals page lists pending requests as cards showing:

- the action and its **tier badge**
- the **requested state**
- the **rollback ID** and **plan hash**
- the **expiry** time
- **Approve** and **Defer** buttons

Approving requires typing `CONFIRM`. A wrong value is refused without consuming the nonce. Decisions post to `/api/approvals/decision` with the plan's nonce, and every decision is written to the audit chain.

Enforced semantics: nothing is auto-granted; a Tier 3 request without admin plus the literal `CONFIRM` is refused; an expired request cannot be approved; a replayed nonce is rejected across restarts.

---

## Daily reports

A nine-section markdown report is generated locally on schedule and saved to `reports\YYYY-MM-DD.md`:

1. Header / posture
2. Host health
3. Local services
4. TaskOS digest
5. Swarm / agent status
6. Maintenance / quarantine
7. Safety / approvals
8. AI usage (redacted)
9. Next best action

The schedule is a cron expression with up to 30 minutes of jitter. The report page splits the markdown into collapsible cards with a table of contents, syntax-highlighted code blocks, expand/collapse controls, and a collapsed raw-markdown fallback, plus Copy report, Download Markdown, and Refresh. If the machine is off at the scheduled time, no report is generated retroactively.

---

## Notifications

Native Windows notifications are implemented with a message-only window and `Shell_NotifyIconW` balloon tips. They are **off by default** and opt-in with `AGY_HOST_TOASTS=1`. The host notifies on a ready daily report, a pending approval, and a kill-switch state change; each send is recorded in the audit log. If the notification subsystem is unavailable, the host degrades gracefully and the tray/text UI remains the reliable cue.

---

## Accessibility and theming

Implemented: semantic landmarks, `aria-live` regions on chat output, reports, the approval queue, and kill-switch feedback; `aria-label` on every control; visible `:focus-visible` outlines; a `.visually-hidden` utility; roles on status messages; and a legible default contrast ratio.

Implemented: per-status icon silhouettes and approval-count badges on the tray, system/light/dark theme preferences applied immediately, `forced-colors` handling, and `prefers-reduced-motion` overrides in addition to the semantic landmarks, `aria-live` regions, labelled controls, visible focus outlines, and contrast work listed above.

---

## Known limitations

| # | Limitation | Detail / workaround |
|---|---|---|
| 1 | Windows toast delivery depends on the local notification subsystem | Toasts are opt-in via `AGY_HOST_TOASTS`; watch the tray icon and the relevant page if they do not appear. |
| 2 | Chat history stores metadata only; no cancel-all control | Send a new message or use **Stop**; keep your own notes for conversation text. |
| 3 | Named-pipe IPC is scaffold only; peer-SID check is a stub | Tray and daemon share one process, so there is no privilege split yet. |
| 4 | No installer `.exe` is published in v1.3.0 | Windows signing secrets are absent; install from the verified archive. |
| 5 | Settings backend, quiet-hours, autostart, and update-channel controls are informational/disabled | Edit `config\config.json`; the app never writes a Run key, and the current installer has no autostart task. |
| 6 | The Mesh page is reserved | Loopback-only registry records exist, but no dialer or listener is shipped. |
| 7 | Doctor page is read-only; full chain verification needs the CLI | Run `agy-hostctl doctor` in a terminal. |
| 8 | v1.3.0 writes chat history to the legacy spaced folder | Later builds migrate it to `%LOCALAPPDATA%\agy-host\state\` and leave the old file intact. |
| 9 | Published v1.3.0 archives predate two startup fixes | Use a later build or the latest source if you hit a startup failure; see [CHANGELOG.md](CHANGELOG.md). |

---

## Release pipeline

```text
dev push → CI green → promote-dev-to-main → main push → release.yml
→ release-please (auto-merge) → tag vX.Y.Z → goreleaser → assets
```

Every commit promoted to `main` produces a release with archives, `checksums.txt`, a sigstore signature over the checksums, and SBOMs — no manual approval step. CI runs unit tests on Windows and Linux, the race detector, `go vet`, `gofmt`, adversarial and accessibility suites, determinism checks, `docker-validate`, and coverage gates (total ≥ 50 %, security ≥ 60 %, update ≥ 70 %).

The release workflow also builds per-architecture Inno Setup installers and validates the script on dev pushes, but publishes an installer only when Windows signing is configured. See [Known limitations](#-known-limitations) for v1.3.0.

`CHANGELOG.md` is the authoritative release history; [Production Release Evidence](docs/production-release-evidence.md) holds the verification trail.

---

## Documentation

| Document | Description |
|---|---|
| [Manual](docs/manual/00-overview.md) | Plain-English start here: install, run, features, troubleshooting, privacy |
| [Docs index](docs/README.md) | All documentation in one place |
| [Deep Technical User Guide](docs/USER-GUIDE.md) | Config reference, safety model, audit chain, CLI |
| [Product brief](docs/product/README.md) | Positioning, target users, competitive frame |
| [API](docs/api/README.md) | Loopback WebHost and CLI surface |
| [Architecture](docs/architecture/README.md) | System design and boundaries |
| [Deployment](docs/deployment/README.md) | Install, packaging, service mode |
| [Production Release Evidence](docs/production-release-evidence.md) | Verification trail |
| [Changelog](CHANGELOG.md) | Release history |
| [Support](SUPPORT.md) | How to ask for help |
| [Contributing](CONTRIBUTING.md) | Development workflow |
| [Security Policy](SECURITY.md) | Vulnerability reporting |

---

## Contributing

1. Keep changes local-first and safety-preserving — no remote defaults, no implicit egress.
2. Run `gofmt -l .`, `go vet ./...`, and `go test ./...` before opening a pull request.
3. Use Conventional Commits; the release pipeline reads them.
4. Never commit secrets, signing keys, tokens, or local state files.
5. Security-sensitive changes need adversarial tests that fail without the fix.

---

## License

MIT — see [LICENSE](LICENSE) for the terms that apply to this repository.

---

*AGY Host Assistant — local-first host stewardship for Windows. Read-only by default, auditable by design.*
