# Approvals

> The Approvals page is at `/approvals`.

## The core rule

**Nothing that changes your machine is ever auto-granted.** Every mutating request must be signed, shown to you, and explicitly confirmed by you. If you do nothing, nothing happens.

## The tier ladder

Every capability the assistant can propose is classified into one of five tiers:

| Tier | Name | Examples | Behaviour |
|---|---|---|---|
| **0** | Silent read-only | `doctor`, `discovery.list`, `taskos.snapshot` | Auto-approved. No prompt, recorded in the audit log. |
| **1** | Notify, reversible | `report.generate` | Recorded and surfaced, but no confirmation prompt. |
| **2** | Explicit confirm | `kill-switch`, `taskos.observatory.start`, `quarantine.restore` | Signed plan + typed `CONFIRM`. |
| **3** | Admin + typed confirm | `elevated.broker`, `update.apply` | Requires an **elevated** context **and** the literal `CONFIRM`. |
| **4** | Never automatable | `shell.exec`, `wildcard.delete` | **Permanently refused.** No approval path exists. |

Tier 4 is not "locked behind an admin password" — it is refused by the policy engine unconditionally.

## The hard invariants

These are enforced by the policy engine, not by convention:

- **No wildcard deletion.** A path containing `*`, `?`, `{`, or `}` is blocked.
- **No symlink, junction, or reparse-point traversal.** Paths are resolved and compared; a mismatch is blocked.
- **No deletion from profile or cloud-sync roots** — Desktop, Documents, Downloads, OneDrive, Dropbox, Google Drive, iCloud, Box, pCloud, MEGA, Nextcloud, ownCloud, Synology Drive, Proton Drive, Amazon Drive, Creative Cloud, Yandex Disk.
- **Recycle Bin or versioned quarantine only.** Never a hard delete.
- **Batch caps**: 500 files and 2 GiB per operation.
- **Fail closed on ambiguity.** An unclear path, ACL, ownership, or mount state is a refusal, not a guess.
- **No free-form shell to a model.** The assistant proposes structured capabilities; it never hands a model a command line.

## Reviewing the queue

Each pending request is a card showing:

| Field | Meaning |
|---|---|
| **Action** | What the request would do (for example `kill-switch`, `quarantine.restore`) |
| **Tier badge** | The tier that governs the request |
| **Requested state** | The state being asked for (for the kill switch: Engaged or Released) |
| **Rollback ID** | The rollback manifest to use if the change must be reverted |
| **Plan hash** | The hash of the signed plan |
| **Diff summary** | A short preview of what would change, when one is available |
| **Expiry** | When the request lapses |
| **Approve / Defer** | The two available decisions |

## Acting on a request

### Approve

1. Type the literal string **`CONFIRM`** into the confirmation box on the card.
2. Click **Approve**.

If the typed value does not match exactly, the request is **refused and the nonce is not consumed** — you can try again. For Tier 3 requests, an elevated context is also required, and the literal `CONFIRM` is what the policy engine checks.

### Defer

Clicking **Defer** leaves the request pending. It expires on its own after **5 minutes** from issue. Expiry consumes the nonce, so a lapsed request cannot be approved later.

## The signed plan and the plan hash

Every Tier 2+ request is issued as a **signed plan**:

1. The broker creates a plan containing the action, the requested state, a random **nonce**, an issue timestamp, and an expiry.
2. The plan's **plan hash** is a SHA-256 digest over the canonical JSON of those fields.
3. The plan is signed with an **Ed25519** key held by the approval manager.
4. When you approve, the engine re-computes the hash and re-checks the signature. It then verifies the request ID, the nonce, the requested state, and the typed confirmation all match the pending plan.

The plan hash is what binds your approval to *that specific* plan. If any field changes, the hash changes and the approval is refused.

## The nonce and replay protection

Each request carries a nonce: 16–64 printable ASCII characters, generated randomly.

- A nonce is issued exactly once.
- When a request is approved, deferred, or expired, the nonce is **consumed**.
- A consumed nonce is remembered across restarts in the durable replay store.
- Re-submitting a consumed nonce is rejected as a replay.

A failed apply still leaves the nonce consumed. You cannot retry the same request into a different outcome — you must request a fresh plan.

## The kill switch

The kill switch is a **Tier 2** action and it takes **two steps**. You cannot flip it with a single boolean request — a bare `{active: true}` with no plan is rejected.

### Engaging

1. Go to **Settings**.
2. Tick **Engage kill switch**.
3. Click **Request kill switch change**. The app asks the approval broker for a plan and shows you its ID, requested state, tier, and expiry.
4. Type **`CONFIRM`** into the **Type CONFIRM to approve** box.
5. Click **Approve and apply**.

The engine verifies the plan, the requested state, the nonce, and the typed confirmation before persisting the change. Feedback appears under the form (`Kill Switch: Engaged`).

### Releasing

Same flow, with the checkbox unticked.

### What it does

Once engaged, the kill switch stops **every mutation and every discovery action**. Pending approvals are marked `kill-switched` and their nonces are consumed, so nothing that was queued can slip through afterwards.

> Releasing the kill switch still goes through the same two-step signed-plan flow. There is no shortcut, and the kill switch being active does not block its own release.

## The audit chain

Every approval decision, kill-switch change, report generation, notification attempt, and daemon lifecycle event is appended to `audit\audit.jsonl` as a **hash-linked chain**:

- each entry records the hash of the previous entry,
- the hash is computed over the entry's canonical JSON,
- `Append` re-verifies the whole chain before extending it, so a tampered log is **detected, not silently accepted**,
- `agy-hostctl doctor` runs the verifier and reports the first bad line.

See the [Deep Technical User Guide](../USER-GUIDE.md#audit-chain) for the cryptographic details.

## Next

[Reports](06-reports.md) — the daily summary.

---

*AGY Host Assistant — local-first host stewardship for Windows. Read-only by default, auditable by design.*
