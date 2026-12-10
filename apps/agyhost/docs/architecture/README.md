# Architecture

## System shape

AGY Host is a per-user Windows tray application with an embedded loopback WebHost and a daemon-style subsystem set. The released package contains three static binaries:

| Binary | Role |
|---|---|
| `agy-host.exe` | Win32 tray, context menu, embedded WebHost |
| `agy-hostd.exe` | Per-user daemon: radar, scheduler, reports, audit, state |
| `agy-hostctl.exe` | `doctor` and `mcp` CLI commands |

In the current build the tray process hosts both the UI and the daemon subsystems in one process. The named-pipe split under `internal/ipc` is scaffolded, not live; the peer-SID check is not an authentication boundary yet.

## Boundaries

```text
Browser on this machine
        │ loopback HTTP only
        ▼
agy-host.exe ── Win32 tray ── WebHost 127.0.0.1:<ephemeral>
        │
        ▼ (in-process wiring)
daemon subsystems
  ├─ discovery radar
  ├─ scheduler + report generator
  ├─ approval policy engine
  ├─ durable nonce replay store
  └─ hash-linked audit chain
        │
        ▼ (outbound loopback HTTP only)
Magpie :3425 │ TaskOS :4550 │ Ollama :11434 │ LM Studio :1234
```

## Trust boundaries

| Boundary | Enforcement |
|---|---|
| Network → WebHost | Binds only to `127.0.0.1`; exact host check, session cookie with `HttpOnly` + `SameSite=Strict`, CSRF token on mutations, same-origin checks, CSP, no external assets |
| User → configuration | Every load normalises unsafe fields back to Tier 0, egress `deny`, mutations off, kill switch off, telemetry off, and loopback-only discovery/chat |
| Chat model → host | The system prompt restricts proposals to small read-only capabilities; free-form shell proposals are rejected |
| Proposal → mutation | Signed dry-run plan, canonical plan hash, typed `CONFIRM`, tier policy, nonce replay store, durable audit record |
| Audit data → tampering | Append-only JSONL with previous-entry hashes; `AuditLog.Verify()` and `agy-hostctl doctor` detect modification |
| Discovery → external services | Fixed loopback ports and allowlisted handshakes; no arbitrary host or port is probed |

## Data boundaries

All local state is under `%LOCALAPPDATA%\agy-host\`. The app writes no registry key except an optional per-user `PATH` entry from the installer's opt-in task. It creates no Windows service and no scheduled task. Later builds migrate legacy chat history from `%LOCALAPPDATA%\AGY Host\` into this data directory; no message text is persisted.

## What is deliberately absent

- No public TCP listener.
- No remote API, telemetry endpoint, or cloud storage integration.
- No live privilege boundary between tray and daemon.
- No elevated broker in the release artifacts.
- No mesh dialer or listener; the Mesh page is reserved.
- No auto-update mechanism; the settings control is informational.

For endpoint details see [API](../api/README.md); for build-by-build behaviour see the [technical guide](../USER-GUIDE.md).
