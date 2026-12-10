# Glossary

## A

**Audit chain** — The append-only, hash-linked log at `audit\audit.jsonl`. Each entry contains the hash of the previous entry, so altering, reordering, or removing any entry breaks verification from that point on. `agy-hostctl doctor` runs the verifier. See [Approvals](05-approvals.md#the-audit-chain).

**Authenticode** — The Windows code-signing system. The discovery radar checks whether the binary owning a discovered port has a valid Authenticode signature and reports the result on the Integrations card.

## C

**Cosign** — The [sigstore](https://github.com/sigstore/cosign) tool used to sign release artifacts. Each release ships `checksums.txt.sigstore.json`, a **keyless** signature bundle over `checksums.txt`, verifiable with `cosign verify-blob`. Keyless means the signing identity comes from the CI provider's OIDC token — there is no long-lived private key to leak.

**Confirmation (typed)** — The literal string `CONFIRM` that a user must type to approve a Tier 2+ request. It is checked exactly. A wrong value is refused and the nonce is **not** consumed.

**Cron expression** — The schedule format used for the daily report (for example `08:00` or `0 8 * * *`). The report schedule is a cron expression with up to 30 minutes of jitter applied.

## D

**Discovery radar** — The read-only scanner that probes Magpie (3425), TaskOS (4550), Ollama (11434), and LM Studio (1234) on `127.0.0.1` and reports what it found. See [Integrations](04-integrations.md).

**Durable replay store** — The persisted record of consumed nonces (`state\replay.json`). It survives restarts so a used approval cannot be replayed later.

## E

**Ed25519** — The digital signature algorithm used to sign approval plans. The approval manager holds the key pair in memory and signs the plan hash, action, and nonce.

**Egress** — Any network traffic leaving the machine. The app's egress policy is pinned to `deny` on every configuration load and cannot be widened by editing `config.json`. See [Privacy and Data](12-privacy-and-data.md).

**Ephemeral port** — A port chosen by the operating system at bind time rather than a fixed one. The local web host binds to `127.0.0.1:0` and gets an ephemeral port, so the URL changes every start.

## F

**Fail-closed** — The design rule that an ambiguous, malformed, or unverifiable condition results in a refusal rather than a guess or a permissive fallback. The config normaliser, the policy engine, and the audit appender all fail closed.

## H

**Hash-linked** — The property of an audit chain where each entry includes the previous entry's hash, so the entries form a verifiable sequence.

## K

**Kill switch** — The emergency control that stops every mutation and discovery action immediately. It is a Tier 2 action and requires a two-step signed-plan + typed-confirmation flow. See [Approvals](05-approvals.md#the-kill-switch).

## L

**Loopback** — The `127.0.0.0/8` range, meaning "this machine only". Every network destination in the app is loopback: the web host binds to it, the radar probes it, and chat providers are validated against it. A non-loopback base URL is rejected outright.

## M

**Magpie** — The local AI router on port `3425` and the default chat provider. It can expose a model catalogue and an MCP hub.

**Mesh** — A reserved feature. The mesh registry stores loopback-only endpoint records (up to 64, with TTL expiry), but there is no dialer or listener yet, so the Mesh page shows no live data.

**Model catalogue** — The list of models a provider advertises via `GET /models`. It fills the model picker in Chat.

## N

**Nonce** — A random 16–64 character printable-ASCII token attached to each approval request. It is issued once, consumed when the request is approved, deferred, or expired, and remembered in the replay store so it cannot be reused. See [Approvals](05-approvals.md#the-nonce-and-replay-protection).

## P

**Plan hash** — A SHA-256 digest over the canonical JSON of an approval plan's essential fields (action, requested state, request ID, nonce, issued-at, expiry). The approval signature covers this hash. It is what binds your approval to that exact plan — change any field and the hash changes.

**Policy engine** — The code that classifies every capability into a tier and decides whether it may proceed. See [Approvals](05-approvals.md#the-tier-ladder).

## Q

**Quarantine** — The versioned holding area (`quarantine\`) where reversible changes are kept instead of being hard-deleted. A rollback manifest lets a change be undone.

## R

**Recycle Bin** — Where deletions go. The policy engine permits Recycle Bin deletion or versioned quarantine — never a hard delete.

**Replay** — The attempt to reuse an approval request or nonce that has already been resolved. Replays are rejected, including across restarts.

## S

**SBOM** — Software Bill of Materials: a machine-readable inventory of what is inside a build. Each release publishes CycloneDX and SPDX SBOMs for every archive.

**Signed plan** — An approval request packaged as a plan with a canonical hash, an Ed25519 signature, a nonce, and an expiry. The engine re-verifies the hash and signature before applying anything.

**Safety tier** — The 0–4 classification of how dangerous a capability is, and therefore what confirmation it requires. See [Approvals](05-approvals.md#the-tier-ladder).

## T

**TaskOS** — The local agent-orchestration runtime on port `4550`. The radar reads a read-only allowlist of its endpoints and surfaces its facts (plans, leases, dirty repositories, next action) on the Integrations cards and in the daily report.

**Tier** — The safety classification of a capability. Tier 0 is silent read-only; Tier 1 is notify; Tier 2 needs an explicit typed confirmation; Tier 3 additionally needs an elevated context; Tier 4 is never automatable.

**Tier 4** — The permanently-refused tier. `shell.exec` and `wildcard.delete` live here. There is no approval path and no override.

**Truncate** — To cut a log or history file back to a size limit. The chat history is truncated at 50 sessions (oldest dropped first) and the persisted discovery model list is capped at 256 entries.

## W

**Wildcard deletion** — Deleting by pattern (`*.tmp`, `folder\*`). It is Tier 4 and permanently blocked. The policy engine also rejects any path containing `*`, `?`, `{`, or `}`.

---

*AGY Host Assistant — local-first host stewardship for Windows. Read-only by default, auditable by design.*
