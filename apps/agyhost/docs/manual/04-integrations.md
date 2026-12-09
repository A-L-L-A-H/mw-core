# Integrations

> The Integrations page is at `/integrations`.

## What the discovery radar does

The radar is a read-only scanner that finds the local AI services running on your machine. It runs:

- at startup,
- every `discovery.interval` (default **5 minutes**),
- on demand via the **Refresh** button on the Integrations page.

For each allow-listed port it opens a TCP connection to `127.0.0.1`, identifies the owning process, and performs a service-specific identity handshake. **Only loopback addresses are ever contacted.**

## The four targets

| Target | Port | Probed endpoints | Identity handshake |
|---|---|---|---|
| **Magpie** | 3425 | `GET /`, `GET /v1/models`, `GET /v1/magpie/mcp` | Name, version, PID, model count, advertised APIs, MCP hub and MCP servers |
| **TaskOS** | 4550 | `GET /healthz`, `GET /.well-known/mw-capabilities`, `GET /api/snapshot` | Service name, version, capability list filtered to read-only endpoints |
| **Ollama** | 11434 | `GET /api/tags` | Tag catalogue (model names and count) |
| **LM Studio** | 1234 | `GET /v1/models` | Model catalogue; identity confirmed when the payload carries LM Studio's `organization_owner` marker, otherwise reported as `openai-compatible` |

The radar additionally reads a small set of **read-only local signals**:

- **TaskOS runtime files** under `%USERPROFILE%\.plan-taskos\` — `config.json`, `mcp.json`, `registry.json`, `observatory.pid` (existence and modification time only).
- **Windows startup entries** — the `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` key is read (never written) and its entries are listed.

## What each card shows

| Field | Meaning |
|---|---|
| Name | `magpie`, `taskos`, `ollama`, `lmstudio` |
| Status badge | Reachable or not |
| Port | The loopback port it was found on |
| Version | Reported by the service's own handshake |
| PID | Process ID of the owning process |
| Process owner | The Windows account that owns the process |
| Executable path | Full path to the running binary |
| Signature | Whether the owning binary's Authenticode signature verified |
| Latency | Round-trip time of the probe |
| Model list | The advertised model IDs (capped at 256 entries in the persisted state; the true total is recorded separately) |
| TaskOS facts | For TaskOS: plans, leases, dirty repositories, next action |
| Capabilities | The read-only capability list the service advertises |

A **Refresh** button re-runs the scan on demand.

> The radar does **not** start, stop, or restart services. It is strictly an observer. Starting a service is something you do in that service's own UI.

## Warnings you may see

| Warning | What it means | What to do |
|---|---|---|
| A provider is listening on a **non-loopback address** | Something on your network can reach it | Reconfigure the provider to bind `127.0.0.1` only |
| TaskOS **port mismatch** | TaskOS is running but not on port 4550 | Start TaskOS on the expected port, or ignore if you do not use it |
| TaskOS **stale PID** | The recorded PID no longer matches a live process | Restart TaskOS |
| A **Run key without a matching scheduled task** (or the reverse) | Startup configuration and scheduled tasks disagree | Review your startup entries |

## Setup recipes

### Magpie (default provider)

1. Start Magpie so that it listens on `127.0.0.1:3425`.
2. Open **Integrations** and confirm the Magpie card shows a version and a model count.
3. Open **Chat** — the model picker should populate from `/v1/models`.

### Ollama

1. Install and start Ollama.
2. Pull a model: `ollama pull llama3.2`.
3. Ollama listens on `127.0.0.1:11434` by default. The radar finds it and reads the tag catalogue.
4. To make Ollama the chat backend, set `chat.default_provider` to `"ollama"` in `config.json` and restart. See [Settings and Config](07-settings-and-config.md#chat--backend).

> If Ollama is configured to listen on `0.0.0.0` or a LAN address, the radar will warn you. Reconfigure it to `127.0.0.1`.

### LM Studio

1. Install LM Studio and start its local server.
2. Enable the server on port `1234` and load at least one model.
3. The radar identifies it from `/v1/models`.
4. Set `chat.default_provider` to `"lmstudio"` in `config.json` and restart to use it for chat.

### TaskOS

1. Start TaskOS so that it listens on `127.0.0.1:4550`.
2. The radar reads `/healthz` and `/.well-known/mw-capabilities`, then filters the advertised endpoint list down to an **allowlist of read-only endpoints** — `/healthz`, `/.well-known/mw-capabilities`, `/api/snapshot`, `/api/policy`, `/api/automation/status`, `/api/scheduler/status`, `/api/registry`, `/api/proofs`, `/api/graph`, `/api/impact`, `/api/reconciliation`, `/api/swarm`, `/api/mesh`.
3. Mutation endpoints are never advertised by the radar and never called.
4. TaskOS facts (plans, leases, dirty repos, next action) then appear on the Integrations cards and in section 4 of the [daily report](06-reports.md).

## Disabling the radar

Set `discovery.enabled` to `false` in `config.json` and restart. The radar then does no probing at all.

## Next

[Approvals](05-approvals.md) — the safety layer.

---

*AGY Host Assistant — local-first host stewardship for Windows. Read-only by default, auditable by design.*
