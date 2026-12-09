# API Surface

AGY Host exposes a loopback-only HTTP surface from `agy-host.exe` and a small command-line surface from `agy-hostctl.exe`. There is no public TCP listener and no remote API.

## WebHost conventions

- The server binds to `127.0.0.1:0`; the chosen URL is printed on startup.
- Pages are served from `/` and the named sections below.
- JSON endpoints return JSON errors, not plaintext `http.Error` bodies.
- Mutating endpoints require a same-origin request and CSRF token. The CSRF token is available from `GET /api/csrf` and embedded into rendered pages.
- `GET /api/config` is a read-only, non-secret projection of the effective configuration. It never returns API keys, tokens, passwords, or provider URLs.

## Pages

| Path | Purpose |
|---|---|
| `/` | Landing page |
| `/chat` | Local-model chat with model picker and history entry management |
| `/integrations` | Discovery radar, TaskOS facts, capabilities, and refresh |
| `/approvals` | Pending approval cards with approve/defer controls |
| `/report` | Latest daily report rendered as cards |
| `/settings` | Posture, kill switch, theme, chat history, and informational controls |
| `/mesh` | Reserved local mesh page; no dialer or listener is shipped |
| `/doctor` | Read-only doctor snapshot; full verification requires the CLI |
| `/assets/` | Local static assets |

## JSON endpoints

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/api/status` | Liveness, bound address, posture, kill-switch state |
| `GET` | `/api/config` | Effective safety tier, egress, mutation flag, kill-switch state, telemetry, loopback flag, report schedule, chat backend, and data directory |
| `GET` | `/api/csrf` | Issue the same-origin CSRF token |
| `GET` | `/api/discovery` | Last discovery snapshot |
| `GET` | `/api/taskos` | TaskOS status and warnings |
| `POST` | `/api/chat` | Stream a chat reply from a validated loopback provider |
| `GET` | `/api/chat/models` | Provider model catalogue and warnings |
| `GET` | `/api/chat/history` | List chat session metadata |
| `DELETE` / `POST` | `/api/chat/history` | Delete one chat session by `conversation_id` |
| `GET` | `/api/approvals` | List pending approvals as sanitized views |
| `POST` | `/api/approvals/decision` | Approve or defer a non-kill-switch request |
| `GET` | `/api/report` | Latest daily report as Markdown |
| `GET` | `/api/settings/kill-switch` | Current kill-switch state |
| `POST` | `/api/settings/kill-switch/plan` | Request a signed Tier 2 kill-switch plan |
| `POST` | `/api/settings/kill-switch` | Apply a planned kill-switch change with request ID, nonce, and typed confirmation |
| `GET` | `/api/integrations` | Registered local adapters |
| `GET` | `/api/integrations/capabilities` | Cached adapter capabilities and update time |
| `POST` | `/api/integrations/refresh` | Re-probe local adapters |
| `POST` | `/api/integrations/observatory/start` | Record a local-only audit entry; starts no service |
| `GET` | `/.well-known/agy-capabilities` | Advertised local capability set |

## Command line

| Command | Behaviour |
|---|---|
| `agy-hostctl doctor` | Loads and migrates configuration, checks the audit chain, and exits non-zero on failure |
| `agy-hostctl mcp` | Prints a read-only capability view refreshed from local adapters |

`agy-hostd.exe` is the per-user daemon process; its state and subsystems are wired in-process with the tray host today. The named-pipe IPC layer is scaffolded but not live, so it is not an API surface for integrators.

See the [technical guide](../USER-GUIDE.md) for implementation details and the [manual](../manual/00-overview.md) for task-oriented instructions.
