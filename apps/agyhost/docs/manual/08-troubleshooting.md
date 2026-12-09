# Troubleshooting

## Quick diagnostics first

```powershell
agy-hostctl doctor
```

Expected output:

```text
doctor: OK version=2 safety_tier=0 kill_switch=false
```

A non-zero exit means either the configuration could not be loaded or the audit chain failed verification. The failing output names the problem:

| Output | Meaning |
|---|---|
| `doctor: OK ...` | Everything is fine. |
| `doctor audit: audit chain unverifiable at line N` | The audit chain failed verification at line N. See [Audit chain problems](#audit-chain-problems). |
| A config error | The configuration file could not be parsed or loaded. See [Config problems](#config-problems). |

The local log is at:

```text
%LOCALAPPDATA%\agy-host\logs\agy-host.log
```

```powershell
Get-Content "$env:LOCALAPPDATA\agy-host\logs\agy-host.log" -Tail 50
```

## Tray icon

| Symptom | Cause | Fix |
|---|---|---|
| No tray icon after starting | The process exited, or Explorer restarted before the icon re-registered | Re-run `agy-host.exe`; check `logs\agy-host.log` |
| Icon shows the wrong state | The state is encoded in shape and colour, and the tooltip carries the text | Hover the icon for the text cue |
| Icon is hard to read at your scale | The silhouettes are small by design | Hover for the tooltip; open the relevant page |
| Starting a second copy prints `agy-host is already running` | The single-instance guard is working | Nothing to do — only one instance runs at a time |

## Chat

| Symptom | Cause | Fix |
|---|---|---|
| Reply starts with `[Offline Mode]` | No provider answered on any loopback port | Open **Integrations** and check which ports are up; start the provider you want |
| Model picker is empty | The provider's `/models` catalogue is unreachable | Check the port in **Integrations**; the picker falls back to the configured default |
| Streaming stops early or the full reply never appears | The provider cannot stream, or the request was cancelled | Check the feedback line under the composer; press Send again |
| `provider host "…" is not loopback` | A base URL was edited to a non-loopback address | Restore `http://127.0.0.1:<port>/v1` — non-loopback URLs are refused on purpose |
| `provider base URL must include an explicit port` | A URL was written without a port | Add the port: `http://127.0.0.1:3425/v1` |
| Model picker warns about filesystem access | The model advertises filesystem capability (for example `group/fs`) | It is opt-in — choose another model, or accept it deliberately |
| Model picker warns the default is not advertised | The configured default is not in the provider's catalogue | Pick a model from the list, or set the matching default in `config.json` |
| Chat history is empty after a restart | On v1.3.0 the history file is written to `%LOCALAPPDATA%\AGY Host\` (with a space), not `%LOCALAPPDATA%\agy-host\` | Later builds read the hyphenated path and migrate the legacy file forward; see [Chat](03-chat.md#chat-history) for the v1.3.0 note |

## Integrations

| Symptom | Cause | Fix |
|---|---|---|
| Integrations page shows nothing | The radar is disabled, or no providers are running | Check `discovery.enabled` in `config.json`; start a provider |
| A provider shows a non-loopback warning | The provider is bound to a LAN address | Reconfigure the provider to bind `127.0.0.1` only |
| TaskOS port mismatch warning | TaskOS is running on a different port | Start TaskOS on `127.0.0.1:4550`, or ignore it if you do not use TaskOS |
| TaskOS stale PID warning | The recorded PID is no longer live | Restart TaskOS |
| Run key / scheduled task mismatch warning | Startup entries and scheduled tasks disagree | Review your startup configuration |
| The cards look stale | The radar runs every 5 minutes | Click **Refresh** to rescan now |

## Approvals and the kill switch

| Symptom | Cause | Fix |
|---|---|---|
| Approve says "Type CONFIRM to approve this request." | The typed value did not match exactly | Type the literal `CONFIRM` — no extra spaces, no quotes |
| The request disappeared | It expired after 5 minutes | Request a fresh plan |
| `approval replay` | The nonce was already consumed | Request a fresh plan; do not reuse an old one |
| `approval nonce mismatch` | The nonce supplied does not match the pending plan | Reload the Approvals page and use the current card |
| Kill switch request fails with a server error | The replay store is corrupt or unwritable | Fix `state\replay.json` (or its directory), then retry |
| Kill switch shows "Unknown" | The status fetch failed | Reload the page; check the tray icon |
| A bare boolean kill-switch request is rejected | The kill switch requires a signed plan | Use the two-step flow on the **Settings** page |
| A Tier 3 request cannot be approved | It needs an elevated context | Run the app in an elevated terminal, or leave it to the operator |

## Reports

| Symptom | Cause | Fix |
|---|---|---|
| No report for today | The machine was off at the scheduled time — reports are not generated retroactively | Use **Refresh** on the Report page, or wait for tomorrow |
| Report arrives later than scheduled | Up to 30 minutes of jitter is applied by design | Nothing to do |
| Report card layout or table of contents looks wrong | The page renders markdown into DOM cards | Reload the page; open `reports\YYYY-MM-DD.md` directly |
| Reports are not being generated at all | `reporting.enabled` is `false`, or the schedule is invalid | Check `config.json`; the schedule must be a valid cron expression |
| I want yesterday's report | Only one file per date is written | `Get-ChildItem "$env:LOCALAPPDATA\agy-host\reports\*.md"` lists them all |

## Notifications

| Symptom | Cause | Fix |
|---|---|---|
| No toast appears | Toasts are **off by default**; they require `AGY_HOST_TOASTS=1` | Set the environment variable and restart — see [Settings and Config](07-settings-and-config.md#windows-notifications) |
| No toast appears even after enabling | The local notification subsystem is unavailable, or the send failed | Check the tray icon (always reliable) and look for `toast.send` in the audit log |
| Toasts stop after a restart | The environment variable is session-scoped unless you set it for the user account | `SetEnvironmentVariable('AGY_HOST_TOASTS', '1', 'User')` |

## Config problems

| Symptom | Cause | Fix |
|---|---|---|
| Your config edits keep reverting | Fail-closed normalisation overwrites unsafe values | **Expected.** The file cannot widen safety — see [Normalisation rules](07-settings-and-config.md#normalisation-rules) |
| `doctor` reports a config error | The file is not valid JSON, or cannot be read | Delete the file and restart — the defaults are regenerated |
| The chat backend did not change | The backend is read at startup | Restart the app after editing `config.json` |
| The discovery interval did not change | Same reason — restart required | Restart the app |
| `doctor: OK` but the app behaves oddly | The daemon and the CLI read the same file; the app may be running an older process | Quit the tray from the context menu and start it again |

## Audit chain problems

| Symptom | Cause | Fix |
|---|---|---|
| `doctor audit: audit chain unverifiable at line N` | An entry in `audit\audit.jsonl` was modified, reordered, or removed | Restore the file from your backup. The chain cannot be repaired in place — that is the point |
| The audit log grows large | Every decision, report, notification attempt, and lifecycle event is appended | Archive old entries and start a fresh file. Do **not** edit the retained prefix — the hash chain covers it |
| The audit log is missing | The data directory was deleted | There is no remote copy. Reports and logs survive separately in their own folders |

## Install problems

| Symptom | Cause | Fix |
|---|---|---|
| `daemon state unavailable: ...` on startup | The data directory could not be prepared | Run `agy-hostctl doctor` once — it creates the directory and its subfolders — then start the tray again |
| The app exits with `Failed to find GetModuleHandleW procedure in user32.dll` | You are running the v1.3.0 binary, which bound that Win32 procedure to the wrong DLL and panicked at startup | Use a later build or the current source; the tray now resolves every Win32 procedure from its owning DLL and degrades to an error instead of a panic |
| The app exits with `daemon state unavailable: no persisted kill-switch state` | You are running the v1.3.0 binary, whose startup pre-check blocked a brand-new profile before the daemon could bootstrap the default state | Use a later build or the current source; the daemon now creates the default fail-closed kill-switch state itself |
| The archive hash does not match `checksums.txt` | Corrupted or tampered download | Delete the archive and download it again. Do not run it |
| `cosign verify-blob` fails | Wrong bundle, or the identity regexp does not match the release workflow | Check that you downloaded `checksums.txt.sigstore.json` from the same release as `checksums.txt` |
| The tray app flashes and exits | Another instance is already running, or a startup error was printed to the console | Run `agy-host.exe` from a terminal to read the error message |
| Windows SmartScreen warns about the file | The binaries are not Authenticode-signed | Verify the SHA-256 checksum and the cosign signature instead — see [Install](01-install.md#step-3--verify-the-checksum-do-not-skip-this) |

## Still stuck?

Open an issue at [github.com/A-L-L-A-H/mw-agyhost/issues](https://github.com/A-L-L-A-H/mw-agyhost/issues). Include:

- the output of `agy-hostctl doctor`,
- the relevant lines from `logs\agy-host.log`,
- your Windows version and architecture,
- the AGY Host version.

Do not attach your `config.json` or audit log without checking it first — the audit log contains file paths from your machine.

## Next

[Uninstall](09-uninstall.md) — removing the app.

---

*AGY Host Assistant — local-first host stewardship for Windows. Read-only by default, auditable by design.*
