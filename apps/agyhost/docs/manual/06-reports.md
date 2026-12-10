# Reports

> The Report page is at `/report`.

## What the daily report is

A **nine-section markdown report** is generated locally on a schedule and written to disk. It is a readable snapshot of your machine's posture and the local AI ecosystem around it — nothing in it is sent anywhere.

Each report is written as two files:

```text
%LOCALAPPDATA%\agy-host\reports\YYYY-MM-DD.md
%LOCALAPPDATA%\agy-host\reports\YYYY-MM-DD.html
```

The `.html` file is a standalone, escaped copy of the same content, so you can open it in any browser or drop it into a report you write.

## The nine sections

| # | Section | What is in it |
|---|---|---|
| 1 | **Header / Posture** | Date, generation time, kill-switch state, and the posture line: `local-first, read-only by default` and `Egress: denied unless explicit allow` |
| 2 | **Host Health** | Disk, updates, battery, temperature, OS, uptime |
| 3 | **Local Services** | What the discovery radar found — each service, its status, port, and version |
| 4 | **TaskOS Digest** | Plans, leases, dirty repositories, next action |
| 5 | **Swarm / Agent Status** | Jobs, mesh targets, stale work |
| 6 | **Maintenance / Quarantine** | Dry-runs pending, actions taken, rollback IDs |
| 7 | **Safety / Approvals** | Pending and denied requests |
| 8 | **AI Usage (redacted)** | Model usage and latency with credential-shaped values redacted |
| 9 | **Next Best Action** | One reversible recommendation |

Every report generation is written to the audit chain as `report.generate`, with the paths of both files.

## The schedule

| Setting | Value |
|---|---|
| Default schedule | `08:00` local time |
| Format | A cron expression |
| Jitter | Up to 30 minutes |

The jitter exists so that a fleet of machines does not all wake at the same instant. **Your report may land up to 30 minutes after the scheduled time.**

To change it, edit `reporting.schedule` in `config.json` and restart. See [Settings and Config](07-settings-and-config.md#reporting).

> **If the machine is off at the scheduled time, that day's report is not generated retroactively.** There is no catch-up run when the machine wakes up. You can still generate one on demand from the Report page.

## The Report page

The page renders the markdown into **collapsible cards**, not a wall of raw text:

- a table of contents linking to each of the nine sections,
- syntax-highlighted code blocks,
- **Expand all** and **Collapse all** controls,
- the first section open by default,
- **Copy report** — the whole report to the clipboard,
- **Download Markdown** — saves the `.md` file,
- **Refresh** — reloads the latest report,
- a collapsed **Raw markdown** panel at the bottom with the exact source.

## Reading the report offline

The files are plain markdown. Open them in any editor:

```powershell
Get-Content "$env:LOCALAPPDATA\agy-host\reports\$(Get-Date -Format 'yyyy-MM-dd').md"
```

Or list every report you have:

```powershell
Get-ChildItem "$env:LOCALAPPDATA\agy-host\reports\*.md" | Sort-Object Name
```

## Back up your reports

Reports are the most human-readable output the app produces. Copy the `reports\` folder wherever you like — it contains no message text and no credentials.

```powershell
Copy-Item "$env:LOCALAPPDATA\agy-host\reports" "$env:USERPROFILE\Documents\agy-host-reports" -Recurse
```

See [Privacy and Data](12-privacy-and-data.md) for what is and is not in these files.

## Next

[Settings and Config](07-settings-and-config.md) — change the schedule and everything else.

---

*AGY Host Assistant — local-first host stewardship for Windows. Read-only by default, auditable by design.*
