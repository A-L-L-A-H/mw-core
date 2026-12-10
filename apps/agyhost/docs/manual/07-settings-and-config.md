# Settings and Config

> The Settings page is at `/settings`. The configuration file is at `%LOCALAPPDATA%\agy-host\config\config.json`.

## The Settings page

The page is organised into four areas.

### Safety — Kill Switch

The two-step, signed-plan, typed-confirmation control described in [Approvals](05-approvals.md#the-kill-switch).

### Posture

A read-only statement of the effective configuration:

| Field | Meaning |
|---|---|
| Safety tier | The effective tier (always `0` after normalisation) |
| Egress | Always `deny` after normalisation |
| Data directory | Where your data lives |
| Report schedule | The effective schedule |
| Chat backend | The provider that was read at startup |
| Theme preference | `system`, `light`, or `dark` |

### Chat & Backend

**Informational in this build.** The backend radio group and the Ollama / LM Studio URL and model fields are rendered as a disabled fieldset. The backend is read from `config.json` at startup, so change it on the host that runs the daemon and restart. The page tells you exactly this.

Below that, **Chat History** lists your saved sessions with metadata (model, backend, port, timestamps) and a delete control per session. The exact file path is shown there too.

### UI & Behavior

| Panel | State |
|---|---|
| **Theme** | Works. Choose `system`, `light`, or `dark` and click **Save Theme**. Changes apply immediately and are remembered on this device. |
| **Quiet Hours** | **Not enforced yet.** The fields are disabled and the save button is greyed out. The daemon will read quiet hours from the config once notification scheduling ships. |
| **Autostart** | **Not available.** The fields are disabled and the current installer has no autostart task — only a desktop-shortcut task and an optional per-user `PATH` task. The app never writes a Run key. |

### Updates

**Informational in this build.** The stable/beta radio group is disabled because the auto-updater is not wired up. Updates are manual today: download the new archive from [GitHub Releases](https://github.com/A-L-L-A-H/mw-agyhost/releases/latest) and replace the files.

## The configuration file

Path: `%LOCALAPPDATA%\agy-host\config\config.json`
Schema version: **2**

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

### Field reference

| Key | Type | Default | Meaning |
|---|---|---|---|
| `version` | int | `2` | On-disk schema version. Rewritten to the current version on load. |
| `host.data_dir` | string | `""` | Override for the data directory. Empty means `%LOCALAPPDATA%\agy-host`. |
| `host.log_dir` | string | `""` | Override for the log directory. Empty means `<data-dir>\logs`. |
| `host.ui` | string | `"tray+webhost"` | The UI surfaces the host runs. |
| `discovery.enabled` | bool | `true` | Whether the radar runs at all. |
| `discovery.interval` | duration string | `"5m"` | How often the radar rescans. Go duration format (`30s`, `5m`, `1h`). An unparseable value falls back to 5 minutes. |
| `discovery.allow_loopback_only` | bool | `true` | Forced to `true` on every load. |
| `chat.default_provider` | string | `"magpie"` | Which provider chat uses first. One of `magpie`, `ollama`, `lmstudio`. |
| `chat.loopback_only` | bool | `true` | Forced to `true` on every load. |
| `reporting.enabled` | bool | `true` | Whether the daily report is generated. |
| `reporting.schedule` | string | `"08:00"` | Cron expression for the daily report. |
| `reporting.local_time` | string | `"08:00"` | Legacy alias for `schedule`. Kept in sync; `schedule` wins when they disagree. |
| `safety.default_tier` | int | `0` | Forced to `0` on every load. |
| `safety.safety_tier` | int | `0` | Forced to `0` on every load. |
| `safety.kill_switch` | bool | `false` | Forced to `false` on every load. The live state is persisted separately in `state\kill-switch.json`. |
| `safety.allow_mutations` | bool | `false` | Forced to `false` on every load. |
| `safety.egress` | string | `"deny"` | Forced to `"deny"` on every load. |
| `safety.telemetry` | bool | `false` | Forced to `false` on every load. |

## Normalisation rules

Every time the configuration is loaded, a normalisation pass runs. It is **total** — it cannot fail, and malformed values become the safe default rather than an error:

| Rule | Effect |
|---|---|
| Tier pinning | `safety.default_tier` and `safety.safety_tier` are set to `0` |
| Egress pinning | `safety.egress` is set to `"deny"` |
| Mutation pinning | `safety.allow_mutations` is set to `false` |
| Kill-switch pinning | `safety.kill_switch` is set to `false` |
| Telemetry pinning | `safety.telemetry` is set to `false` |
| Loopback pinning | `discovery.allow_loopback_only` and `chat.loopback_only` are set to `true` |
| Alias sync | `reporting.schedule` and `reporting.local_time` are kept in sync; `schedule` wins on conflict |
| Fallback | Empty schedule falls back to `"08:00"` |
| Version | `version` is set to the current schema version |

**What this means for you:** editing the file to enable mutations, telemetry, or egress has **no effect**. The values are overwritten, not trusted. This is deliberate — the safety posture is enforced by code, not by the file's contents.

**What you *can* change:** `discovery.enabled`, `discovery.interval`, `chat.default_provider`, `reporting.enabled`, `reporting.schedule`, `host.data_dir`, `host.log_dir`, and `host.ui`. Changes to these take effect on the next start.

## Where state lives (not in `config.json`)

| File | Contents |
|---|---|
| `state\discovery.json` | The last discovery snapshot |
| `state\replay.json` | The durable nonce / replay store |
| `state\kill-switch.json` | The persisted kill-switch state |
| `state\chat-history.jsonl` | Chat session metadata (see [Chat](03-chat.md#chat-history)) |

These are not user-editable. The web host's session token, CSRF token, and replay-protection state are internal and are never exposed for editing.

## Windows notifications

Toast notifications are **off by default** and enabled with an environment variable:

```powershell
$env:AGY_HOST_TOASTS = '1'
& "$env:LOCALAPPDATA\agy-host\agy-host.exe"
```

Accepted values are `1`, `true`, `yes`, and `on` (case-insensitive). Anything else — including an unset variable — keeps toasts **disabled**.

To make it permanent for your user account:

```powershell
[Environment]::SetEnvironmentVariable('AGY_HOST_TOASTS', '1', 'User')
```

Every send attempt is written to the audit log as `toast.send`, whether it succeeded or failed. The tray icon and its tooltip are always the reliable cue. See [Troubleshooting](08-troubleshooting.md#no-toast-appears).

## Verifying your changes

```powershell
agy-hostctl doctor
```

Expected output:

```text
doctor: OK version=2 safety_tier=0 kill_switch=false
```

A non-zero exit means the config failed to load or the audit chain failed verification.

## Next

[Troubleshooting](08-troubleshooting.md) — when something does not work.

---

*AGY Host Assistant — local-first host stewardship for Windows. Read-only by default, auditable by design.*
