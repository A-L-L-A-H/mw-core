# Chat

> The Chat page is at `/chat`. Left-click the tray icon to open it.

## What Chat is

Chat sends your message to a **local** model running on your own machine and streams the reply back. It never talks to a cloud provider.

## Providers

| Provider | Address | Default model | Timeout |
|---|---|---|---|
| **Magpie** (default) | `http://127.0.0.1:3425/v1` | `group/never-stuck` | 30 s |
| **Ollama** | `http://127.0.0.1:11434/v1` | `llama3.2` | 20 s |
| **LM Studio** | `http://127.0.0.1:1234/v1` | `local-model` | 20 s |

The default provider is Magpie. Change it in `config.json` under `chat.default_provider` and restart — the Settings page's backend radio group is informational in this build. See [Settings and Config](07-settings-and-config.md#chat--backend).

If Magpie is not running, the client falls through to the next provider. If **none** are reachable, you get an explicit offline response rather than a silent failure:

```text
[Offline Mode] Unable to reach local AI providers (...). I can still report host status and diagnostics.
```

The rest of the app — discovery radar, approvals, reports, doctor, settings — works fine with zero providers installed.

## The model picker

The picker is filled from the provider's own catalogue (`GET /models`). If the provider exposes no catalogue, the picker falls back to the configured default model.

Two warnings can appear next to a model:

- **`model "…" enables filesystem access; opt-in only`** — shown for models that advertise filesystem capability (for example Magpie's `group/fs`). Pick it deliberately.
- **`model "…" belongs to the group namespace and may require opt-in`** — shown for `group/`-prefixed model IDs.

If the configured default is not in the catalogue, you also get a warning. That is a warning, not an error — the provider may still route the model.

## Streaming and cancelling

Replies stream token by token when the provider supports streaming. A **Stop** button cancels an in-flight generation. If the provider cannot stream, the whole reply arrives at once.

## Loopback-only is enforced, not suggested

Before any request leaves the process, the provider base URL is validated. A URL is **rejected outright** if it:

- is not plain `http` (HTTPS is refused on purpose — accepting it would imply trusting a local CA the app has no reason to trust),
- contains embedded credentials (`user:pass@`),
- contains a query string or a fragment,
- omits an explicit port, or has an invalid one,
- resolves to a host that is not `localhost` or a loopback IP.

Selecting a different model cannot widen this — it changes the request body, not the destination.

## Redaction

Credential-looking values are stripped before the prompt leaves the process. Both `token=…`/`api_key:…`/`password=…` style assignments and `Bearer <token>` headers are replaced with `[REDACTED]` while keeping the key visible so the entry stays diagnosable.

Sensitive local paths are also redacted from anything written to the local log.

## Chat History

Chat sessions are saved as JSONL — one line per conversation — inside the app's data directory:

```text
%LOCALAPPDATA%\agy-host\state\chat-history.jsonl
```

The file holds **metadata only**:

| Stored | Not stored |
|---|---|
| Conversation ID | Message text |
| Model name | Your prompts |
| Backend name | The assistant's replies |
| Redacted endpoint URL and port | Attachments |
| Quiet-hours flag | |
| Created and last-accessed timestamps | |

The file is capped at **50 sessions**; the oldest are dropped first. You can delete individual sessions from the **Settings → Chat History** list, and start a fresh conversation with **New conversation** in Chat.

> **Note for v1.3.0 users:** the released v1.3.0 binary writes chat history to `%LOCALAPPDATA%\AGY Host\state\chat-history.jsonl` (with a space in the folder name) instead of `%LOCALAPPDATA%\agy-host\`. Later builds fix this: they read the history from the hyphenated path and, on startup, copy any legacy file from the spaced folder forward — the legacy file is left on disk, never overwritten and never deleted. If you want to tidy up manually, delete `%LOCALAPPDATA%\AGY Host\` once you have confirmed the sessions appear in **Settings → Chat History**.

## What the assistant is allowed to do

The chat system prompt limits the assistant to proposing a small set of **structured capabilities** — it never hands free-form shell commands to a model:

- `host.status`
- `discovery.list`
- `taskos.snapshot`
- `report.latest`
- `doctor.check`

Anything that would mutate your machine still has to go through the [approval flow](05-approvals.md).

## Troubleshooting chat

| Symptom | What to check |
|---|---|
| Reply starts with `[Offline Mode]` | No provider answered. Open **Integrations** and see which ports are up. |
| Model picker is empty | The provider's `/models` catalogue is unreachable. Check the port in [Integrations](04-integrations.md). |
| Reply stops halfway | The request was cancelled, or the provider dropped the stream. Press Send again. |
| "not loopback" error | A base URL was edited to a non-loopback address. Restore `http://127.0.0.1:<port>/v1`. |
| Model picker shows a filesystem warning | That model advertises filesystem capability. It is opt-in — choose another model if you do not want it. |

More in [Troubleshooting](08-troubleshooting.md).

## Next

[Integrations](04-integrations.md) — see what the app found on your machine.

---

*AGY Host Assistant — local-first host stewardship for Windows. Read-only by default, auditable by design.*
