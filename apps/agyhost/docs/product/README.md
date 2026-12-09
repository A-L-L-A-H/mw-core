# Product Brief

## Positioning

**AGY Host Assistant is a local-first Windows tray companion for understanding and safely maintaining a PC that also runs local AI tooling.**

A local LLM client answers prompts. AGY Host is the supervisory layer around the machine: it shows which local services are present, keeps chat restricted to loopback, turns maintenance ideas into structured capability proposals, requires tiered approval before changes, and records decisions in a hash-linked audit trail. It is deliberately not a remote-management platform or an autonomous agent.

## Target segments

| Segment | Job to be done | Why this product fits | Why it may not fit |
|---|---|---|---|
| **Indie AI tinkerer** | Run and inspect Magpie, Ollama, LM Studio, and TaskOS without guessing what is listening | Discovery radar, model picker, offline degradation, loopback-only chat | If all you need is a chat window, a bare LLM client is simpler |
| **Privacy-conscious pro user** | Use local AI without telemetry or accidental cloud calls | Egress pinned to `deny`, telemetry pinned to `false`, loopback-only provider validation, chat prompt redaction, metadata-only history | If you need cloud model access or cross-device sync, this is the wrong posture |
| **Small IT team** | Give technically capable users a consistent, reviewable safety workflow on Windows | Tiers 0–4, signed plans, typed `CONFIRM`, nonce replay store, kill switch, audit chain, doctor CLI | No central console, remote policy, service mode, or elevated broker is shipped |

## Jobs to be done

1. **See the local stack.** Scan fixed loopback ports and report service status, version, PID, owner, and warnings.
2. **Talk to local models safely.** Stream chat from a validated loopback provider, with a model catalogue and redaction before the prompt leaves the process.
3. **Understand the PC at a glance.** Read a nine-section daily report generated locally.
4. **Make changes deliberately.** Route mutations through tiered approval, signed dry-run plans, typed confirmation, and replay protection.
5. **Prove what happened.** Append decisions to a tamper-evident audit log and verify it with `agy-hostctl doctor`.

## Safety model as differentiator

The safety model is enforced in code, not merely described in settings:

- Configuration normalisation pins tier `0`, egress `deny`, mutations `false`, kill switch `false`, telemetry `false`, and loopback-only discovery/chat on every load.
- Mutations are tiered; Tier 4 actions are never automatable and Tier 2 kill-switch changes require a signed plan plus typed `CONFIRM`.
- Approval evidence is Ed25519-signed and bound to a canonical plan hash and requested state; nonces are replay-protected across restarts.
- The audit log is append-only and hash-linked; a failed verification makes `doctor` exit non-zero.
- The chat assistant can propose only a small allowlist of read-only capabilities. It is never handed free-form shell execution.

## Competitive frame

| Alternative | What it does well | Where AGY Host sits |
|---|---|---|
| **Bare local LLM clients** (Ollama UI, LM Studio, chat front ends) | Excellent model management and conversational UX | AGY Host adds host visibility, local-service discovery, approval gates, audit evidence, and fail-closed defaults |
| **Heavyweight IT suites** | Central policy, inventory, remote action, compliance reporting | AGY Host is a small per-user tray app with no central server, no remote control, and no elevated Windows service |
| **Shell scripts / DIY automation** | Maximum flexibility | AGY Host trades arbitrary power for structured proposals, typed confirmation, replay protection, and a reviewable record |

## Pricing and licensing posture

The repository is public and MIT-licensed. There is no paid tier, subscription, licence key, or telemetry-funded feature in the code. Distribution is through GitHub Releases with checksums, keyless signatures, and SBOMs. See [LICENSE](../../LICENSE).

## Roadmap honesty

Implemented in v1.3.0: native tray, loopback WebHost, chat, discovery radar, approval cards, two-step kill switch, durable nonce replay, hash-linked audit chain, daily report, doctor CLI, themes, and opt-in Windows balloon tips.

Not shipped: a live named-pipe privilege boundary, a functioning local mesh, central management, auto-update selection, runtime quiet hours, an elevated broker, and a published Windows installer `.exe` in v1.3.0. Screenshots are not embedded until they can be captured from a real running build.

## Known limitations

| Limitation | Consequence |
|---|---|
| Named-pipe IPC is scaffold only | Tray and daemon share one process; there is no privilege split |
| Mesh page is reserved | No mesh dialer or listener is shipped |
| Settings backend, quiet hours, autostart, and update channel are informational/disabled | Use `config.json`; the current installer has no autostart task |
| Doctor page is read-only | Full audit-chain verification requires `agy-hostctl doctor` |
| No installer `.exe` is published in v1.3.0 | Install from the verified archive |
| Chat history stores metadata only | Message text is not persisted and there is no cancel-all control |

See the [technical guide](../USER-GUIDE.md) for the complete build-by-build detail and the [manual](../manual/00-overview.md) for everyday use.
