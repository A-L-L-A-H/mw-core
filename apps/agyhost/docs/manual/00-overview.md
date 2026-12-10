# Overview — What AGY Host Assistant Is

> **New here?** Read this page, then go to [Install](01-install.md) and [First Run](02-first-run.md).

![AGY Host Assistant banner](../../assets/branding/banner.svg)

## In 30 seconds

AGY Host Assistant is a small Windows program that lives in your system tray. It gives you one place to:

- **See** which local AI services are running on your machine (Magpie, Ollama, LM Studio, TaskOS).
- **Talk** to those local models without anything leaving your computer.
- **Approve** anything that would change your machine — every mutation needs a signed plan and a typed `CONFIRM`.
- **Read** a daily report of your machine's health and posture.
- **Prove** what happened: every approval, decision, and state change is written to a tamper-evident audit log you can verify yourself.

It is read-only by default. Nothing mutates your PC until you explicitly approve it, and some categories of change (boot configuration, drivers, Defender, credentials) are permanently blocked.

## What it actually does

| Capability | What you get |
|---|---|
| Native Windows tray | A status icon in the notification area with seven menu actions; re-registers itself after an Explorer restart |
| Local chat | Streaming chat against Magpie (`127.0.0.1:3425`), Ollama (`11434`), or LM Studio (`1234`) — loopback only |
| Discovery radar | Probes the four known local service ports on a schedule and reports status, port, version, PID, and warnings |
| Approval queue | One card per pending request, showing tier, requested state, rollback ID, plan hash, and expiry |
| Kill switch | A two-step, signed-plan, typed-confirmation switch that stops every mutation and discovery action |
| Daily report | A nine-section markdown report written to disk, rendered as cards in the browser |
| Audit chain | Append-only, hash-linked JSONL log with a verifier you can run from the command line |

## Why not just use ChatGPT locally yourself?

Because a bare local LLM client is a **chat box**. AGY Host Assistant is the **safety and visibility layer around** it:

- A bare client has no idea which local services are even running. The discovery radar does.
- A bare client will happily call any tool it is handed. AGY Host Assistant's policy engine classifies every action into a tier, refuses Tier 4 outright, and requires a signed plan plus typed `CONFIRM` for anything that mutates.
- A bare client leaves you with "trust me". AGY Host Assistant leaves you with a hash-linked audit chain and `agy-hostctl doctor` to verify it.

**The honest counter-case:** if you run one provider, one model, and never let it touch anything, a bare client (Ollama's own UI, LM Studio, `llama.cpp`) is simpler and lighter. AGY Host Assistant earns its keep when you have *several* local services, an agent runtime that can propose actions, or a machine whose audit trail matters to you.

## Who it's for

- Developers and power users running local LLMs who want a safety layer instead of raw tool access.
- Privacy-conscious users who need a verifiable "nothing leaves this machine" story, not a promise.
- People managing a busy Windows machine who want a daily readable summary instead of a dashboard to check.

## Who it's NOT for

- Cloud-first users. There is no remote mode, no hosted relay, and no multi-device management. This is a per-machine, per-user tool.
- Anyone who wants a "magic button" that does things without confirmation. The whole point is the opposite.
- Managed enterprise environments that need centralised policy, remote telemetry, or an admin service. Those are not built here.
- macOS or Linux users. Windows 10/11 only.

## Where to go next

| I want to… | Go to |
|---|---|
| Install it | [Install](01-install.md) |
| Understand what the tray icon means | [First Run](02-first-run.md) |
| Use the chat | [Chat](03-chat.md) |
| Hook up my local services | [Integrations](04-integrations.md) |
| Approve or refuse an action | [Approvals](05-approvals.md) |
| Read the daily report | [Reports](06-reports.md) |
| Change settings or the config file | [Settings and Config](07-settings-and-config.md) |
| Fix something that is broken | [Troubleshooting](08-troubleshooting.md) |
| Remove it | [Uninstall](09-uninstall.md) |
| Get quick answers | [FAQ](10-faq.md) |
| Look up a term | [Glossary](11-glossary.md) |
| Know exactly what is stored where | [Privacy and Data](12-privacy-and-data.md) |
| Read the engineering details | [Deep Technical User Guide](../USER-GUIDE.md) |

---

*AGY Host Assistant — local-first host stewardship for Windows. Read-only by default, auditable by design.*
