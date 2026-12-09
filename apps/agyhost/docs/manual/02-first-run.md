# First Run

> **New here?** Go to [Install](01-install.md) first, then come back.

## What happens when you start `agy-host.exe`

1. A **status icon appears in your system tray** (the notification area next to the clock).
2. A local web server binds to `127.0.0.1` on an **ephemeral port** — a random high port chosen at each start. Nothing is exposed to your network. The startup line printed to the console tells you the address:

   ```text
   agy-host <build> UI: http://127.0.0.1:<port>
   ```

3. The app creates its data directory and the folders it needs (see [Where your data lives](#where-your-data-lives)).
4. The discovery radar runs its first scan immediately, then repeats every 5 minutes by default.

## Reading the tray icon

The icon encodes status in **both shape and colour**, so you do not have to rely on colour alone.

| Shape | Colour | Meaning | Tooltip |
|---|---|---|---|
| Solid disc | Green | Healthy — services reachable, nothing pending | `AGY Host - Healthy` |
| Ring with a centre dot | Amber | One or more approvals are pending; a small badge shows the count | `AGY Host - N approval(s) pending` |
| Triangle | Orange | Degraded — something is wrong | `AGY Host - Degraded` |
| Square with a bar cut out | Red | Kill switch engaged | `AGY Host - Kill Switch Engaged` |
| Hollow ring | Blue | Busy — work in progress | `AGY Host - Busy` |

Hover the icon for the text cue if the shape is hard to read at your display scale.

## Opening the pages

**Left-click** the tray icon to open Chat in your default browser. **Right-click** for the context menu:

| Menu item | Opens | What you get |
|---|---|---|
| Chat | `/chat` | Talk to your local models |
| Integrations | `/integrations` | Discovery radar results and warnings |
| Approvals | `/approvals` | Pending mutation requests |
| Report | `/report` | The latest daily report |
| Settings | `/settings` | Kill switch, posture facts, theme, chat history list |
| Doctor | `/doctor` | Read-only local health snapshot |
| Quit | — | Stops the tray process |

Every page also has a top navigation bar with the same destinations, plus a **Mesh** page that is reserved for a future local mesh registry and currently shows no live data.

If Explorer restarts (for example after a display-driver crash), the tray icon re-registers itself automatically.

## Where your data lives

The app keeps everything under one directory:

```text
%LOCALAPPDATA%\agy-host\
├── config\config.json     configuration, schema v2 (fail-closed on load)
├── audit\audit.jsonl      hash-linked JSONL audit trail
├── state\                 discovery state, replay/nonce store, kill-switch state
├── reports\               generated YYYY-MM-DD.md and .html reports
├── quarantine\            rollback manifests
└── logs\agy-host.log      rotating local log
```

The folders are created on first run by the config migration step. Nothing outside this directory is written, except the per-user PATH entry if you explicitly opted into the installer's PATH task.

Chat session metadata is stored as a JSONL file inside the same `state\` folder — see [Chat History](03-chat.md#chat-history) for the exact filename.

## Your default posture is fail-closed

On a fresh install, without you changing anything:

| Setting | Value | Meaning |
|---|---|---|
| Safety tier | `0` | Read-only. Nothing is auto-approved as a mutation. |
| Egress | `deny` | The app refuses non-loopback destinations. |
| Allow mutations | `false` | Mutating actions are refused. |
| Kill switch | `false` | Not engaged (but ready to use). |
| Telemetry | `false` | Nothing is collected or sent. |
| Discovery | loopback only | The radar only probes `127.0.0.1`. |
| Chat | loopback only | Chat only talks to `127.0.0.1`. |

**This is enforced, not merely defaulted.** Every time the configuration is loaded, a normalisation pass overwrites any unsafe value back to the safe one. If you hand-edit `config.json` to enable mutations or set egress to `allow`, the change is reverted on the next start. That behaviour is intentional — see [Settings and Config](07-settings-and-config.md#normalisation-rules).

## Verify your install

Open a terminal and run:

```powershell
agy-hostctl doctor
```

Expected output looks like:

```text
doctor: OK version=2 safety_tier=0 kill_switch=false
```

The command migrates the configuration (creating the data directory if needed), loads it, and verifies the audit chain. A non-zero exit means either the config could not be loaded or the audit chain failed verification — see [Troubleshooting](08-troubleshooting.md).

## Next

[Chat](03-chat.md) — talk to your local models.

---

*AGY Host Assistant — local-first host stewardship for Windows. Read-only by default, auditable by design.*
