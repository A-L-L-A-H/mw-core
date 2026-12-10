# Privacy and Data

> **The short version:** everything stays on your machine. The app writes to one folder under `%LOCALAPPDATA%`, talks only to `127.0.0.1`, collects no telemetry, and stores no chat message text.

## What never leaves your machine

| Category | Reality |
|---|---|
| **Chat prompts and replies** | Sent to your local provider on `127.0.0.1` and nowhere else. Not written to disk by the app. |
| **Telemetry** | Disabled, and pinned to `false` on every configuration load. There is no telemetry endpoint in the codebase. |
| **Egress** | Pinned to `deny` on every configuration load. Editing `config.json` cannot widen it. |
| **Reports** | Generated locally and written to disk. There is no upload, no sync, and no email path. |
| **Audit log** | A local file. There is no remote copy and no backup feature. |
| **Credentials** | Redacted before the prompt leaves the process, and redacted again before anything is written to the local log or chat history. |
| **Provider data** | The app does not own your Ollama models, your LM Studio models, or your Magpie configuration. Those stay with those tools. |

## The network destinations the app uses

| Destination | Port | Direction | Purpose |
|---|---|---|---|
| The local web host | ephemeral, on `127.0.0.1` | **Listening** | Serves the pages in your browser |
| Magpie | 3425 | Outbound | Chat, model catalogue, MCP advertisement |
| TaskOS | 4550 | Outbound | Read-only health, capabilities, and snapshot |
| Ollama | 11434 | Outbound | Tag catalogue |
| LM Studio | 1234 | Outbound | Model catalogue |
| Windows notification subsystem | — | Local | Balloon tips, only when you enable them |

**There is no other destination.** A provider base URL that is not loopback is rejected before any request is made, and the rejection is not a warning — it is a refusal.

> **Precision, not overclaiming:** the app *does* listen on a TCP port — on `127.0.0.1` only, on an ephemeral port. It is not "invisible to the network"; it is **never reachable from off the machine**.

## Exactly what is stored, and where

Everything lives under:

```text
%LOCALAPPDATA%\agy-host\
```

| Path | Contents | Contains message text? |
|---|---|---|
| `config\config.json` | Your configuration: discovery interval, chat provider, report schedule, safety posture | No |
| `audit\audit.jsonl` | The hash-linked audit trail: approval decisions, kill-switch changes, report generations, notification attempts, daemon lifecycle events | No |
| `state\discovery.json` | The last discovery snapshot: services, ports, PIDs, executables, models, warnings | No |
| `state\replay.json` | The durable nonce / replay store | No |
| `state\kill-switch.json` | The persisted kill-switch state | No |
| `state\chat-history.jsonl` | Chat session **metadata only** — see below | **No** |
| `reports\YYYY-MM-DD.md` | The daily report | No |
| `reports\YYYY-MM-DD.html` | The same report, escaped for viewing in a browser | No |
| `quarantine\` | Rollback manifests for reversible changes | No |
| `logs\agy-host.log` | The rotating local log | No |

### Chat history stores metadata only

Each line of `state\chat-history.jsonl` is one conversation record:

| Stored | Not stored |
|---|---|
| Conversation ID | Your messages |
| Model name | The assistant's replies |
| Backend name | Attachments |
| Redacted endpoint URL and port | |
| Quiet-hours flag | |
| Created and last-accessed timestamps | |

The file is capped at 50 sessions; the oldest are dropped first. You can delete individual sessions from **Settings → Chat History**.

> **v1.3.0 path note:** the released v1.3.0 binary writes chat history to `%LOCALAPPDATA%\AGY Host\state\chat-history.jsonl` (folder name with a space) instead of `%LOCALAPPDATA%\agy-host\state\chat-history.jsonl`. Later builds read the hyphenated path and copy any legacy file from the spaced folder forward on startup; the legacy file is left on disk, never overwritten and never deleted. See [Chat](03-chat.md#chat-history).

### What the audit log records

Every entry is an event, not content:

- an approval was requested / approved / deferred / expired,
- a kill-switch plan was issued and applied,
- a report was generated (with the file paths),
- a notification was attempted (with the result),
- the daemon started or stopped.

Entries are JSON objects with a timestamp, an action name, a subject, a details map, and the hash chain links.

## What the app does not write

- **No registry keys** beyond the optional per-user `PATH` entry, and only if you explicitly opt into the installer's PATH task.
- **No Windows service** — the app is a normal user process.
- **No `HKCU\...\Run` key** — the app never writes one, and the current installer has no autostart task. Autostart is not available in this build.
- **No scheduled task.**
- **No files in `%ProgramData%`, `%ProgramFiles%`, or your Documents folder.**
- **No cloud-sync directories** — the policy engine explicitly blocks OneDrive, Dropbox, Google Drive, iCloud, Box, pCloud, MEGA, Nextcloud, ownCloud, Synology Drive, Proton Drive, Amazon Drive, Creative Cloud, and Yandex Disk roots.

## Redaction

Two independent redaction layers run:

1. **Before the prompt leaves the process.** Credential-shaped values — `token=…`, `api_key:…`, `password=…`, `Bearer <token>` — are replaced with `[REDACTED]` while keeping the key visible so the entry stays diagnosable.
2. **Before anything is written to the log.** Credential patterns and user-specific Windows paths (`C:\Users\<name>\…`) are replaced in the local log.

The report's AI-usage section is generated in redacted form.

## The loopback-only web host

The local web host is the app's attack surface, so it is locked down:

| Control | Behaviour |
|---|---|
| Bind address | `127.0.0.1` only — never `0.0.0.0` |
| Port | Ephemeral, chosen at bind time |
| Host gate | Requests are only accepted for the exact host and port the server bound to |
| Session cookie | `agy-host`, `HttpOnly`, `SameSite=Strict` |
| CSRF | Mutating requests require an `X-CSRF-Token` header |
| Same-origin | Cross-site mutations are rejected |
| CSP | `default-src 'none'; style-src 'self'; script-src 'self'; connect-src 'self'; img-src 'self' data:; form-action 'none'; base-uri 'none'; frame-ancestors 'none'` |

## Fail-closed defaults, enforced in code

On every configuration load, these values are overwritten — they are not merely defaulted:

| Setting | Forced value |
|---|---|
| `safety.default_tier` | `0` |
| `safety.safety_tier` | `0` |
| `safety.egress` | `"deny"` |
| `safety.allow_mutations` | `false` |
| `safety.kill_switch` | `false` |
| `safety.telemetry` | `false` |
| `discovery.allow_loopback_only` | `true` |
| `chat.loopback_only` | `true` |

This means a hand-edited or maliciously modified `config.json` cannot widen the posture. See [Normalisation rules](07-settings-and-config.md#normalisation-rules).

## Windows notifications

Off by default. When you enable them with `AGY_HOST_TOASTS=1`, the app raises a balloon tip for a ready report, a pending approval, and a kill-switch state change. **Every send attempt is written to the audit log** as `toast.send`, whether it succeeded or failed. The notification content is a short status message; no report body, no chat content.

## Your data after uninstall

The installer does **not** delete `%LOCALAPPDATA%\agy-host\`. Your reports and your audit trail stay on disk after uninstall, because the audit trail is evidence and the installer does not get to decide you no longer want it. Removing it is your call — see [Uninstall](09-uninstall.md).

## Questions or concerns

Open an issue at [github.com/A-L-L-A-H/mw-agyhost/issues](https://github.com/A-L-L-A-H/mw-agyhost/issues), or read the [Security Policy](../../SECURITY.md).

---

*AGY Host Assistant — local-first host stewardship for Windows. Read-only by default, auditable by design.*
