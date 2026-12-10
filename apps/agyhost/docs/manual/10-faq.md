# FAQ

## General

### Why not just use ChatGPT locally yourself?

Because a bare local LLM client is a chat box. AGY Host Assistant adds the two things a chat box does not have:

- **Awareness of your machine.** The discovery radar finds the AI services actually running on your PC, identifies the owning process, checks its Authenticode signature, and warns when something is listening on a LAN address instead of loopback.
- **Brakes and evidence.** The tiered policy engine refuses Tier 4 actions outright, requires a signed plan plus typed `CONFIRM` for anything that mutates, and writes every decision to a hash-linked audit chain you can verify with `agy-hostctl doctor`.

**When a bare client is the better answer:** if you run exactly one provider, one model, and never let it touch anything, Ollama's own UI or LM Studio is simpler and lighter. AGY Host Assistant earns its keep when you have several local services, an agent runtime that can propose actions, or a machine whose audit trail matters to you.

### Does it send my data anywhere?

No. Chat only talks to `127.0.0.1`. Non-loopback base URLs are rejected before a request is made. Egress is pinned to `deny` and telemetry to `false` on every configuration load, and those values cannot be widened by editing the config file. The full breakdown is in [Privacy and Data](12-privacy-and-data.md).

### Is it a cloud service in a tray icon?

No. There is no account, no server, no relay, and no remote management. The web UI binds to `127.0.0.1` on an ephemeral port, so only processes on your machine can reach it.

### Does it repair my PC automatically?

No. The daily report is **read-only status** — posture, host health, discovered services, TaskOS digest, approvals, and one reversible recommendation. There is no auto-repair path wired up. If the assistant proposes a change, it goes through the [approval flow](05-approvals.md) first.

### What is the "mesh" page for?

It is **reserved**. The mesh registry stores loopback-only endpoint records, but there is no dialer or listener yet, so the page shows no live data. It is a placeholder for a future local mesh feature, not a working one.

### Does it work without any local AI provider installed?

Yes. The discovery radar, the approvals engine, the daily report, the Doctor page, and Settings all work with zero providers running. Only Chat needs a provider; without one it shows an explicit `[Offline Mode]` message.

### Does it run on macOS or Linux?

No. The tray icon, the notification path, and the installer are Windows-specific. The release publishes `windows_amd64` and `windows_arm64` archives only.

## Install and updates

### Which archive do I download?

`windows_amd64` for Intel/AMD processors, `windows_arm64` for Windows on ARM. Check **Settings → System → About → System type**.

### Is there an installer?

Not in v1.3.0. The release pipeline builds and validates an installer, but it only publishes one when Windows code-signing secrets are configured — and v1.3.0 shipped without them. **An unsigned installer is never uploaded.** Install from the verified archive instead. See [Install](01-install.md#installer-when-available).

### How do I know the download is not tampered with?

Three layers:

1. **SHA-256** — compare the archive hash against `checksums.txt`.
2. **Keyless cosign signature** — `cosign verify-blob --bundle checksums.txt.sigstore.json checksums.txt` proves the checksum file was signed by the release workflow.
3. **SBOMs** — CycloneDX and SPDX bills of materials list exactly what is inside each archive.

### How do I update?

There is no auto-updater. Download the new archive from [GitHub Releases](https://github.com/A-L-L-A-H/mw-agyhost/releases/latest), verify the checksum, and replace the binaries. Your data directory is untouched by an update.

### Does it slow my PC down?

Negligibly. It is three small static binaries. The radar opens a short TCP connection and a couple of read-only HTTP GETs to four loopback ports every 5 minutes, with short timeouts. A hung local service cannot stall a scan. The only continuously-running process is the tray app itself.

## Safety and approvals

### Why do I have to type `CONFIRM`?

So that approving is a deliberate act, not a reflex. A confirmation that can be produced by a stray click is not a confirmation. The literal string is checked exactly — a wrong value is refused and your nonce is **not** consumed, so you can try again.

### What happens if I approve something and it fails?

The nonce stays consumed. You cannot retry the same request into a different outcome — you have to request a fresh plan. This is deliberate: it prevents a failed attempt from being reused to slip a different action through.

### Can I approve something twice?

No. Each request carries a one-time nonce, 16–64 printable ASCII characters. Once a request is approved, deferred, or expired, the nonce is consumed and remembered in the durable replay store — across restarts. Replaying it is refused.

### How long do I have to decide?

**5 minutes** from the moment the plan is issued. After that the request expires on its own, its nonce is consumed, and it cannot be approved.

### Can the assistant run shell commands?

No. `shell.exec` is Tier 4 — **never automatable**. There is no approval path, no override, and no admin bypass. The same applies to wildcard deletion. The assistant proposes a small set of structured capabilities; it never receives free-form shell.

### Can it delete my files?

Not with a wildcard, not through a symlink or junction, not from Desktop/Documents/Downloads or any cloud-sync root, and never as a hard delete. Mutations go to the Recycle Bin or to a versioned quarantine directory, capped at 500 files and 2 GiB per operation. Any ambiguous path, ACL, ownership, or mount state is a refusal.

### What is the kill switch for?

It is the emergency stop. Engaging it halts every mutation and every discovery action immediately and marks all pending approvals as `kill-switched` so nothing queued can slip through. Because it is itself a Tier 2 action, it needs the same two-step signed-plan + typed-confirmation flow — there is no panic button that bypasses the safety model.

### Can I trust the audit log?

You can **verify** it, which is stronger. Each entry carries the hash of the previous one. The verifier recomputes the whole chain, and the appender refuses to extend a chain that fails verification — so tampering is detected rather than silently accepted. `agy-hostctl doctor` runs it and exits non-zero with the failing line number.

### Does the app record my chat messages?

**No.** Chat history stores metadata only: conversation ID, model, backend, redacted endpoint and port, a quiet-hours flag, and timestamps. Your prompts and the assistant's replies are not written to disk. See [Privacy and Data](12-privacy-and-data.md).

## Configuration

### Why did my config edits revert?

Because the safety posture is enforced by code, not by the file. Every load runs a normalisation pass that pins tier to 0, egress to `deny`, mutations to `false`, kill switch to `false`, telemetry to `false`, and discovery/chat to loopback-only. Only `discovery.enabled`, `discovery.interval`, `chat.default_provider`, `reporting.enabled`, `reporting.schedule`, and the `host.*` paths are yours to set. See [Normalisation rules](07-settings-and-config.md#normalisation-rules).

### Why can't I change the chat backend in Settings?

The backend is read once at startup, so the radio group is informational in this build. Edit `chat.default_provider` in `config.json` and restart. The page tells you this too.

### Can I turn off the daily report?

Yes — set `reporting.enabled` to `false` in `config.json` and restart.

### Can I get Windows toasts?

Yes, but they are **off by default** and you have to opt in:

```powershell
$env:AGY_HOST_TOASTS = '1'
```

See [Settings and Config](07-settings-and-config.md#windows-notifications). The tray icon is always the reliable cue.

### Why is the app listening on a port?

The pages are served by a local web host bound to `127.0.0.1` on an **ephemeral** port — a random high port chosen at each start. It is not exposed to your network. The startup line tells you which port: `agy-host <build> UI: http://127.0.0.1:<port>`.

## Data

### What happens to my data on uninstall?

The uninstaller removes the program but **leaves `%LOCALAPPDATA%\agy-host\` on disk** — your reports, audit chain, config, and chat history stay unless you delete them yourself. That is intentional: your audit trail is evidence, and the installer does not get to decide you no longer want it. See [Uninstall](09-uninstall.md).

### Can I back up my data?

Yes. The data directory is plain files. Copy `%LOCALAPPDATA%\agy-host\` wherever you want. The report and audit folders are the interesting parts.

### Does the app store my report and audit files in the cloud?

No. Cloud-sync roots are explicitly blocked by the policy engine, and egress is denied. There is no backup feature.

## Next

[Glossary](11-glossary.md) — definitions of the terms used above.

---

*AGY Host Assistant — local-first host stewardship for Windows. Read-only by default, auditable by design.*
