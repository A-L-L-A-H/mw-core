# AGY Host Assistant — Technical User Guide

![AGY Host Assistant banner](../assets/branding/banner.svg)

> **Looking for the plain-English version?** Read the [User Manual](manual/00-overview.md) instead. It covers installation, first run, chat, integrations, approvals, reports, settings, troubleshooting, uninstall, FAQ, glossary, and privacy in everyday language.
>
> **This guide is the engineering reference.** It keeps the depth: the configuration schema and its normalisation rules, the full safety-tier table, the audit-chain mechanics, the policy invariants, the CLI reference, and the security model. It describes what the code **actually does in the current build** — where a feature is planned but not yet present, it says so rather than describing an aspiration.

---

## Contents

1. [Architecture](#1-architecture)
2. [Binaries](#2-binaries)
3. [Data layout](#3-data-layout)
4. [Configuration reference](#4-configuration-reference)
5. [Safety model](#5-safety-model)
6. [Approval engine](#6-approval-engine)
7. [Audit chain](#7-audit-chain)
8. [Chat](#8-chat)
9. [Discovery radar](#9-discovery-radar)
10. [Daily reports](#10-daily-reports)
11. [WebHost surface](#11-webhost-surface)
12. [Notifications](#12-notifications)
13. [Command line: agy-hostctl](#13-command-line-agy-hostctl)
14. [Accessibility and theming](#14-accessibility-and-theming)
15. [Known limitations](#15-known-limitations)

---

## 1. Architecture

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

The tray process hosts both the UI and the daemon subsystems. The named-pipe split between `agy-host.exe` and `agy-hostd.exe` is scaffolded (`internal/ipc`) but **not live** — there is no privilege boundary between tray and daemon yet, and the named-pipe peer-SID check returns a "phase 0 scaffold" error rather than authenticating anything.

The WebHost binds to `127.0.0.1:0` — an ephemeral port chosen at bind time — and prints the resulting URL on startup:

```text
agy-host <buildinfo> UI: http://127.0.0.1:<port>
```

A single-instance guard (`internal/instance`) ensures only one tray host runs at a time. A second launch prints `agy-host is already running` and exits without disturbing the first.

## 2. Binaries

| Binary | Package | Purpose |
|---|---|---|
| `agy-host.exe` | `cmd/agy-host` | The tray application. Hosts the tray icon, the WebHost, and the daemon subsystems in one process. |
| `agy-hostd.exe` | `cmd/agy-hostd` | The daemon entrypoint, shipped for the future split-process architecture. Not what the tray runs today. |
| `agy-hostctl.exe` | `cmd/agy-hostctl` | `doctor` (config migration + audit-chain verification) and `mcp` (read-only capability listing). |

All three are built with `CGO_ENABLED=0`, so they are statically linked and need no Go runtime on the target machine. Release builds inject `Version`, `Commit`, and `BuildTime` via `-ldflags`.

## 3. Data layout

`%LOCALAPPDATA%\agy-host\` (resolved by `internal/config/paths_windows.go` as `<LOCALAPPDATA>\agy-host`):

```text
config\config.json     configuration, schema v2 (fail-closed on load)
audit\audit.jsonl      hash-linked JSONL audit trail
state\discovery.json   last discovery snapshot
state\replay.json      durable nonce / replay store
state\kill-switch.json persisted kill-switch state
state\chat-history.jsonl chat session metadata (max 50 sessions)
reports\               YYYY-MM-DD.md and YYYY-MM-DD.html
quarantine\            rollback manifests
logs\agy-host.log      rotating local log
```

The subdirectories `config`, `state`, `reports`, `audit`, `quarantine`, and `logs` are created on first run by `config.Migrate()`. The kill-switch state file is created by the daemon's constructor when it is missing.

**There is no SQLite database.** The local SQLite store was removed; approval and job history lives in the hash-linked audit log, and chat session metadata lives in the JSONL history file.

> **v1.3.0 path note:** the released v1.3.0 binary writes chat history to `%LOCALAPPDATA%\AGY Host\state\chat-history.jsonl` (folder name with a space) instead of `%LOCALAPPDATA%\agy-host\state\chat-history.jsonl`. Later builds derive the path from `config.BaseDir()` and copy any legacy file from the spaced folder forward on startup; the legacy file is left on disk, never overwritten and never deleted.

## 4. Configuration reference

File: `%LOCALAPPDATA%\agy-host\config\config.json` — schema version **2**.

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

### 4.1 Field reference

| Key | Type | Default | Notes |
|---|---|---|---|
| `version` | int | `2` | Rewritten to the current schema version on load. |
| `host.data_dir` | string | `""` | Empty means `%LOCALAPPDATA%\agy-host`. |
| `host.log_dir` | string | `""` | Empty means `<data-dir>\logs`. |
| `host.ui` | string | `"tray+webhost"` | The UI surfaces the host runs. |
| `discovery.enabled` | bool | `true` | `false` disables the radar entirely. |
| `discovery.interval` | duration | `"5m"` | Go duration format. An unparseable value falls back to 5 minutes. |
| `discovery.allow_loopback_only` | bool | `true` | Forced to `true` on load. |
| `chat.default_provider` | string | `"magpie"` | `magpie`, `ollama`, or `lmstudio`. Read at startup. |
| `chat.loopback_only` | bool | `true` | Forced to `true` on load. |
| `reporting.enabled` | bool | `true` | `false` disables report generation. |
| `reporting.schedule` | string | `"08:00"` | Cron expression. |
| `reporting.local_time` | string | `"08:00"` | Legacy alias; kept in sync with `schedule`. |
| `safety.default_tier` | int | `0` | Forced to `0` on load. |
| `safety.safety_tier` | int | `0` | Forced to `0` on load. |
| `safety.kill_switch` | bool | `false` | Forced to `false` on load; live state is persisted separately. |
| `safety.allow_mutations` | bool | `false` | Forced to `false` on load. |
| `safety.egress` | string | `"deny"` | Forced to `"deny"` on load. |
| `safety.telemetry` | bool | `false` | Forced to `false` on load. |

### 4.2 Normalisation rules

`normalize()` runs on **every** load and on every save. It is total — it cannot fail, and malformed values become the safe default rather than an error:

| Rule | Effect |
|---|---|
| Tier pinning | `safety.default_tier` and `safety.safety_tier` → `0` |
| Egress pinning | `safety.egress` → `"deny"` |
| Mutation pinning | `safety.allow_mutations` → `false` |
| Kill-switch pinning | `safety.kill_switch` → `false` |
| Telemetry pinning | `safety.telemetry` → `false` |
| Loopback pinning | `discovery.allow_loopback_only` and `chat.loopback_only` → `true` |
| Alias sync | `reporting.schedule` and `reporting.local_time` stay in sync; `schedule` wins on conflict |
| Fallback | Empty schedule → `"08:00"` |
| Version | `version` → the current schema version |

**Consequence:** a hand-edited config cannot widen the safety posture. Editing `config.json` to enable mutations, telemetry, or egress has no effect — the values are overwritten, not trusted.

### 4.3 Writes are atomic

`config.Save()` writes to a temporary file in the same directory, `fsync`s it, sets it to `0600`, then renames it over the target. The rename is atomic, so a reader never observes partial JSON. A best-effort directory `fsync` follows.

### 4.4 WebHost state

The session token, CSRF token, and replay-protection state live under `state\` and are **not** user-editable.

## 5. Safety model

### 5.1 Tiers

| Tier | Internal name | Examples | Confirmation |
|---|---|---|---|
| **0 — Silent read-only** | `Tier0-silent-read-only` | `doctor`, `discovery.list`, `taskos.snapshot` | None — auto-approved, still audited |
| **1 — Notify, reversible** | `Tier1-notify-reversible` | `report.generate` | Recorded and surfaced, no prompt |
| **2 — Explicit confirm** | `Tier2-explicit-confirm` | `kill-switch`, `taskos.observatory.start`, `quarantine.restore` | Signed plan + typed `CONFIRM` |
| **3 — Admin + typed confirm** | `Tier3-admin-typed-confirm` | `elevated.broker`, `update.apply` | Elevated context **and** the literal `CONFIRM` |
| **4 — Never automatable** | `Tier4-never-automatable` | `shell.exec`, `wildcard.delete` | Refused, always |

Tier 4 is not "locked behind an admin password" — the policy engine refuses it unconditionally, before any approval or signature check.

### 5.2 Invariants

These are enforced by `internal/policy`, not by convention:

- **No wildcard deletion.** A path containing `*`, `?`, `{`, or `}` is blocked.
- **No symlink, junction, or reparse-point traversal.** Paths are resolved with `Lstat` and `EvalSymlinks`; a mismatch between the literal and resolved path is blocked, and existing ancestors are inspected too.
- **No deletion from profile or cloud-sync roots** — Desktop, Documents, Downloads, OneDrive, Dropbox, Google Drive, iCloud, Box Sync, pCloud, MEGA, Nextcloud, ownCloud, Synology Drive, Proton Drive, Amazon Drive, Creative Cloud, Yandex Disk.
- **Recycle Bin or versioned quarantine only.** Never a hard delete.
- **Batch caps**: `MaxBatchFiles = 500` and `MaxBatchBytes = 2 GiB` per operation.
- **Fail closed on ambiguity.** An unclear path, ACL, ownership, or mount state is a refusal, not a guess.
- **No free-form shell to a model.** The assistant emits structured capability proposals from a fixed set — `host.status`, `discovery.list`, `taskos.snapshot`, `report.latest`, `doctor.check`.
- **Approval evidence is Ed25519-signed** and bound to the specific plan hash, requested state, and typed confirmation.
- **A failed apply leaves the nonce consumed** and returns an error — the caller cannot retry into a different outcome.

### 5.3 Evaluation order

`policy.Evaluate` checks in a fixed order, and the early checks cannot be bypassed by approval, signature, or a valid tier:

1. Kill switch active → blocked.
2. Tier 4 / `NeverAutomat` → blocked.
3. Tier outside 0–4 → blocked.
4. Wildcard action name or wildcard path evidence → blocked.
5. Expired or invalid signed plan → blocked.
6. Invalid plan or signature validity signal → blocked.
7. Reparse point / junction / symlink evidence → blocked.
8. Unsafe path evidence (including cloud-sync roots) → blocked.
9. Batch caps → blocked.
10. Tier 2+ → requires approval, explicit confirmation, a valid signed plan, and an unexpired plan.
11. Tier 3 / `RequiresAdmin` → additionally requires an admin flag, the literal `CONFIRM`, a non-zero timestamp, and an age within `MaxApprovalAge = 5m`.

## 6. Approval engine

`internal/approvals` owns the decision. The web layer never decides on its own.

### 6.1 Request lifecycle

1. **Request.** The broker looks the action up in the policy registry. A tier below 2 returns `auto-approved` immediately. Otherwise it generates a random nonce (32 random bytes, base64url — always within the 16–64 printable-ASCII bounds), computes the plan hash, and stores a pending request with a 5-minute expiry (`approvalLifetime`).
2. **Review.** The approvals page renders one card per pending request: action, tier badge, requested state, rollback ID, plan hash, diff summary (when available), and expiry.
3. **Decide.** `approve` requires a non-empty `request_id` and `nonce`; `defer` requires the request ID and nonce. A kill-switch decision is refused here — it must go through the dedicated kill-switch endpoint.
4. **Consume.** On approve, defer, or expiry the nonce is consumed and recorded in the durable replay store.

### 6.2 Plan hash and signature

The plan hash is a SHA-256 digest over the canonical JSON of the plan's essential fields:

```json
{
  "action":     "...",
  "active":     true,
  "request_id": "...",
  "nonce":      "...",
  "issued_at":  "...",
  "expires":    "..."
}
```

The approval signature is an **Ed25519** signature over the plan hash, the capability name, the nonce, and the approval timestamp. The public key is carried with the evidence so a verifier can check it independently.

On approval the engine re-computes the hash and re-checks the signature, so a plan modified after issue no longer matches.

### 6.3 Typed confirmation

| Tier | Requirement |
|---|---|
| 2 | A non-empty typed confirmation. The approvals UI requires the literal `CONFIRM`; if a programmatic caller submits an empty value, the manager substitutes `EXPLICIT_CONFIRM`. |
| 3 | The literal `CONFIRM`, **plus** an elevated context. |

A wrong value is refused and the nonce is **not** consumed, so the operator can retry.

### 6.4 Nonce and replay protection

- Nonces are 16–64 printable ASCII characters (code points `0x21`–`0x7e`).
- A nonce can be issued once. Re-issuing a known nonce is refused.
- Consuming a request records the nonce in both an in-memory consumed set and the replay store, with the request's expiry as the replay horizon.
- The durable replay store (`state\replay.json`) survives restarts, so a used approval cannot be replayed later.
- If the replay store is corrupt or unwritable, the endpoint returns a **5xx** rather than misreporting the request as a replay.

### 6.5 Kill switch

The kill switch is the only action with a dedicated approval path. `ApproveKillSwitch` requires, under the manager lock:

- an unexpired, pending request whose action is `kill-switch`,
- a nonce that matches both the request and the plan,
- a requested state that matches the pending plan,
- a recomputed plan hash that matches the stored hash,
- the literal typed confirmation `CONFIRM`.

The global kill-switch gate is scoped so that **release** remains approvable while **engage** is blocked when already active. A bare boolean request with no plan is rejected at the HTTP layer.

When the kill switch engages, every pending request is marked `kill-switched` and its nonce is consumed.

## 7. Audit chain

`audit\audit.jsonl` is append-only and hash-linked:

- Each entry contains the previous entry's hash in a `prev` field and its own hash in a `hash` field.
- The hash is computed over the entry's canonical JSON with the `Hash` field emptied.
- `AuditLog.Verify()` recomputes the entire chain and returns the first failing **1-based line number** together with `ErrAuditTampered`.
- `AuditLog.Append` re-verifies the whole chain **before** extending it, so a tampered log is detected rather than silently accepted.

Events recorded include approval requests and decisions, kill-switch plan issuance and application, report generation (with the output paths), notification attempts (`toast.send`), and daemon lifecycle transitions.

`agy-hostctl doctor` runs the verifier and exits non-zero with the failing line:

```text
doctor audit: audit chain unverifiable at line N
```

Treat the audit log as actively checked tamper-evidence, not as a write-only log.

## 8. Chat

`internal/chat` owns the provider ladder.

### 8.1 Providers

| Name | Base URL | Default model | Timeout |
|---|---|---|---|
| `magpie` | `http://127.0.0.1:3425/v1` | `group/never-stuck` | 30 s |
| `ollama` | `http://127.0.0.1:11434/v1` | `llama3.2` | 20 s |
| `lmstudio` | `http://127.0.0.1:1234/v1` | `local-model` | 20 s |

The client tries each provider in order. Within a provider it tries an endpoint ladder: `/chat/completions`, `/responses`, then `/messages`. The request body is adapted per endpoint (`input` for `/responses`, `max_tokens` for `/messages`).

### 8.2 Loopback validation

`ValidateLoopbackBaseURL` rejects a base URL that:

- is not the plain `http` scheme — HTTPS is refused deliberately, because accepting it would imply trusting a local certificate authority the app has no reason to trust,
- contains user info, a query string, or a fragment,
- omits a host or an explicit valid port,
- has a host that is neither `localhost` nor a loopback IP.

Selecting a different model cannot widen this — it changes the request body, not the destination.

### 8.3 Offline fallback

If every provider and endpoint fails, the client emits an explicit offline message rather than an empty reply:

```text
[Offline Mode] Unable to reach local AI providers (%v). I can still report host status and diagnostics.
```

The rest of the app is unaffected — the radar, approvals, reports, doctor, and settings all work with no provider running.

### 8.4 Model catalogue

`GetModels` queries `GET /models` on the first reachable provider and accepts both the OpenAI-style `data` array and a `models` array. Models whose ID starts with `group/` are flagged as possibly requiring opt-in; the exact ID `group/fs` is flagged as filesystem-enabled. A configured default that is not advertised produces a **warning**, not an error.

### 8.5 Redaction and history

`RedactSecretValues` replaces credential-shaped values — `token=…`, `api_key:…`, `password=…`, `secret=…`, `access_key=…`, and `Bearer <token>` — with `[REDACTED]` while keeping the key visible. It is applied before session metadata is written.

Chat sessions are stored as JSONL, one line per conversation, capped at `maxChatSessions = 50`. Each record holds the conversation ID, model, backend, redacted URL, port, quiet-hours flag, and timestamps. **Message text is never stored.**

## 9. Discovery radar

`internal/discovery` implements the radar.

### 9.1 Allow-list

| Port | Service |
|---|---|
| 3425 | `magpie` |
| 4550 | `taskos` |
| 11434 | `ollama` |
| 1234 | `lmstudio` |

Every probe dials `127.0.0.1:<port>` with a 500 ms context and a 200 ms dial timeout, so a hung local service cannot stall a scan. HTTP probes use a 750 ms client timeout — generous enough for Magpie's ~1 MB model catalogue.

### 9.2 Identity handshakes

| Service | Endpoints | Identity signal |
|---|---|---|
| Magpie | `GET /`, `GET /v1/models`, `GET /v1/magpie/mcp` | Name, version, PID, model count, advertised APIs, MCP hub, MCP servers |
| TaskOS | `GET /healthz`, `GET /.well-known/mw-capabilities` | Service name, version, capability list filtered to the read-only allow-list |
| Ollama | `GET /api/tags` | Tag catalogue |
| LM Studio | `GET /v1/models` | Model catalogue; identity confirmed by the `organization_owner` marker, otherwise reported as `openai-compatible` |

Magpie's `models` field is decoded as raw JSON because it is an array in older builds and a plain count in current ones; `mcp_hub` is likewise decoded as raw JSON because it is a boolean in current builds and a path in older ones.

The persisted model list is capped at `maxDiscoveryModels = 256`; the true total is recorded separately in `ModelsCount`. The full catalogue stays available through the chat client.

### 9.3 TaskOS read-only allow-list

The radar advertises only these TaskOS endpoints:

```text
/healthz  /.well-known/mw-capabilities  /api/snapshot  /api/policy
/api/automation/status  /api/scheduler/status  /api/registry
/api/proofs  /api/graph  /api/impact  /api/reconciliation
/api/swarm  /api/mesh
```

Mutation endpoints are never advertised by the radar and never called.

### 9.4 Other read-only signals

- **TaskOS runtime files** under `%USERPROFILE%\.plan-taskos\`: `config.json`, `mcp.json`, `registry.json`, `observatory.pid` — existence and modification time only.
- **Windows startup entries**: `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` is queried with `reg query` (read-only, never written).
- **Process metadata**: PID, executable path, and owner for each discovered port.
- **Authenticode**: the owning executable's signature is verified and reported.

### 9.5 Schedule and state

The radar runs at startup, then every `discovery.interval` (default 5 minutes), and on demand via `/api/integrations/refresh`. The snapshot is written atomically to `state\discovery.json`.

### 9.6 Warnings

Windows-only warnings cover a provider bound to a non-loopback address, a TaskOS port mismatch, a stale TaskOS PID, and a Run key present without a matching scheduled task (or the reverse).

## 10. Daily reports

`internal/report` generates a nine-section markdown report.

| # | Section |
|---|---|
| 1 | Header / Posture |
| 2 | Host Health |
| 3 | Local Services |
| 4 | TaskOS Digest |
| 5 | Swarm / Agent Status |
| 6 | Maintenance / Quarantine |
| 7 | Safety / Approvals |
| 8 | AI Usage (redacted) |
| 9 | Next Best Action |

The header states the kill-switch state and the posture line: `local-first, read-only by default` and `Egress: denied unless explicit allow`.

Two files are written per day:

```text
reports\YYYY-MM-DD.md
reports\YYYY-MM-DD.html
```

The `.html` file is a standalone escaped copy of the same content.

The schedule is a cron expression with up to **30 minutes of jitter**, so the report may land slightly after the scheduled time. If the machine is off at the scheduled time, that day's report is **not** generated retroactively — there is no catch-up run on wake.

Report generation is audited as `report.generate` with both output paths.

## 11. WebHost surface

### 11.1 Pages

| Route | Page |
|---|---|
| `/` | Index |
| `/chat` | Chat |
| `/integrations` | Integrations |
| `/approvals` | Approvals |
| `/report` | Report |
| `/settings` | Settings |
| `/mesh` | Mesh (reserved — no live data) |
| `/doctor` | Doctor (read-only snapshot) |

### 11.2 HTTP APIs

| Route | Purpose |
|---|---|
| `/api/status` | Host status |
| `/api/config` | Read-only configuration view |
| `/api/csrf` | CSRF token |
| `/api/discovery` | Discovery state |
| `/api/taskos` | TaskOS snapshot |
| `/api/chat` | Chat completion |
| `/api/chat/models` | Model catalogue |
| `/api/chat/history` | Chat session metadata |
| `/api/approvals` | Pending approvals |
| `/api/approvals/decision` | Approve or defer |
| `/api/report` | Latest report |
| `/api/settings/kill-switch` | Kill-switch state |
| `/api/settings/kill-switch/plan` | Kill-switch plan request |
| `/api/integrations` | Integration state |
| `/api/integrations/capabilities` | Adapter capabilities |
| `/api/integrations/refresh` | Rescan now |
| `/api/integrations/observatory/start` | TaskOS observatory start (Tier 2) |
| `/.well-known/agy-capabilities` | Capability advertisement |

### 11.3 Security controls

| Control | Behaviour |
|---|---|
| Bind address | `127.0.0.1:0` — loopback only, ephemeral port |
| Host gate | Requests are only accepted for the exact host and port the server bound to |
| Session cookie | `agy-host`, `HttpOnly`, `SameSite=Strict` |
| CSRF | Mutating requests require an `X-CSRF-Token` header |
| Same-origin | Cross-site mutations are rejected |
| CSP | `default-src 'none'; style-src 'self'; script-src 'self'; connect-src 'self'; img-src 'self' data:; form-action 'none'; base-uri 'none'; frame-ancestors 'none'` |

## 12. Notifications

Native Windows notifications **are implemented**: a message-only window plus `Shell_NotifyIconW` balloon tips (`NIF_INFO`).

**They are opt-in and disabled by default.** The persistent config schema has no notification field, so the toggle is read from the `AGY_HOST_TOASTS` environment variable:

```powershell
$env:AGY_HOST_TOASTS = '1'
```

Accepted values are `1`, `true`, `yes`, and `on`, case-insensitive. Anything else — including an unset variable — keeps toasts disabled. This is deliberate fail-closed behaviour: no toast is ever raised unless a user explicitly enables it.

The host notifies on a ready daily report, a pending approval, and a kill-switch state change. **Every send attempt is written to the audit log** as `toast.send`, whether it succeeded or failed. If the notification subsystem is unavailable, the host degrades gracefully and the tray icon, tooltip, and relevant page remain the reliable cues.

## 13. Command line: `agy-hostctl`

```text
agy-hostctl doctor
agy-hostctl mcp [list|capabilities|json]
```

### `doctor`

Migrates and loads the configuration (creating the data directory and its subfolders if needed), then verifies the audit chain. It prints a one-line summary:

```text
doctor: OK version=2 safety_tier=0 kill_switch=false
```

It exits non-zero on a configuration failure or on tampering:

```text
doctor audit: audit chain unverifiable at line N
```

### `mcp list | capabilities | json`

Prints the **read-only** capability view of the local adapters, refreshing capabilities from the loopback adapters within a 10-second timeout.

## 14. Accessibility and theming

**Accessibility.** Semantic landmarks; `aria-live` regions on chat output, the report, the approval queue, and the kill-switch feedback; `aria-label` on every control; visible `:focus-visible` outlines; a `.visually-hidden` utility; roles on status messages; and a legible default contrast ratio. The repository also ships adversarial and accessibility test suites under `tests/`.

**Theming and status.** Per-status icon silhouettes and an approval-count badge on the tray; `system` / `light` / `dark` theme preferences applied immediately; `forced-colors` handling; and `prefers-reduced-motion` overrides.

**Tray status silhouettes:**

| Shape | Colour | Status |
|---|---|---|
| Solid disc | Green | Healthy |
| Ring with a centre dot | Amber | Approval(s) pending (with count badge) |
| Triangle | Orange | Degraded |
| Square with a bar cut out | Red | Kill switch engaged |
| Hollow ring | Blue | Busy |

The tooltip carries the same state as text: `AGY Host - Healthy`, `AGY Host - N approval(s) pending`, `AGY Host - Degraded`, `AGY Host - Kill Switch Engaged`, `AGY Host - Busy`.

## 15. Known limitations

| # | Limitation | Detail | Workaround |
|---|---|---|---|
| 1 | Windows toast delivery depends on the local notification subsystem | Toasts are opt-in via `AGY_HOST_TOASTS` and disabled by default | Watch the tray icon and the relevant page |
| 2 | Chat history stores metadata only | No message text is persisted, and there is no cancel-all control | Send a new message or use **Stop**; keep your own notes for conversation text |
| 3 | Named-pipe IPC is scaffold only | The peer-SID check is a stub, so there is no privilege split | Tray and daemon share one process |
| 4 | **No installer `.exe` is published in v1.3.0** | The signing gate skips the publish when Windows signing secrets are absent, so an unsigned installer is never uploaded | Install from the verified archive |
| 5 | Settings backend, quiet hours, autostart, and update-channel controls are informational or disabled | The backend and schedule live in `config.json` and apply on restart; quiet hours are not enforced yet; the current installer has no autostart task | Edit `config\config.json`; the app never writes a Run key |
| 6 | The Doctor page is read-only | Full chain verification needs the CLI | Run `agy-hostctl doctor` in a terminal |
| 7 | The Mesh page is reserved | The registry stores loopback-only records, but there is no dialer or listener | None — the feature is not shipped |
| 8 | The installer and the release pipeline build for both architectures, but only the archives are published | Per-architecture Inno Setup installers are validated in CI and publish only when signing is configured | Use the archive |
| 9 | The released archive ships the repository README | The in-archive quick start is minimal | See the [User Manual](manual/00-overview.md) |
| 10 | v1.3.0 writes chat history to `%LOCALAPPDATA%\AGY Host\` | A path inconsistency fixed after the tag | See [Chat](manual/03-chat.md#chat-history) |

---

*AGY Host Assistant — local-first host stewardship for Windows. Read-only by default, auditable by design.*
