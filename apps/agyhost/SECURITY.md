# Security Policy

## Reporting a vulnerability

Report vulnerabilities privately through GitHub's private vulnerability reporting channel for this repository:

**https://github.com/A-L-L-A-H/mw-agyhost/security/advisories/new**

Do not include exploit steps in a public issue. The maintainers use GitHub Security Advisories as the private disclosure channel; there is no separate security email address.

## Supported versions

| Version | Supported |
|---|---|
| Latest published release (`v1.3.0` today) | Yes |
| Older releases | No — upgrade to the latest release |
| Development branch | Best effort; not supported for production |

## Threat model highlights

- Prompt-injected model output is untrusted.
- Local IPC must validate peer SID and bearer token; the named-pipe peer-SID check is scaffold only today.
- Discovery must verify process owner and Authenticode before trust.
- Mutations require tiered confirmation and hash-chained audit records.
- Chat, discovery, and the WebHost are loopback-only; non-loopback provider URLs are rejected.
- Configuration normalisation pins Tier 0, egress `deny`, mutations off, kill switch off, telemetry off, and loopback-only discovery/chat on every load.

## Scope and exclusions

Security issues in the AGY Host code and release pipeline are in scope. Vulnerabilities in local LLM providers (Magpie, Ollama, LM Studio), TaskOS, Windows, or third-party dependencies should be reported to their respective maintainers; AGY Host issues caused by unsafe integration with those tools are in scope here.

For questions that are not security-sensitive, use [SUPPORT.md](SUPPORT.md).
