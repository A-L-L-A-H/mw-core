# AGENTS.md — mw-agyhost

AGY Host Assistant is a local-first Windows host companion. It must remain safe by default.

## Non-negotiable rules

1. Local-first; deny egress unless the user explicitly allows it.
2. Default posture is read-only (Tier 0/1). Mutations require explicit confirmation.
3. Never execute free-form shell commands proposed by an AI model.
4. Never follow symlinks, junctions, or reparse points during maintenance.
5. Never delete from cloud-sync roots or use wildcard deletion.
6. Every mutation requires a signed dry-run plan and an audit record.
7. TaskOS integration is read-only by default.
8. Magpie integration is loopback-only by default.
9. Keep human stewardship roles separate from divine attributes; no sacred imagery or revelation claims.
10. Prefer native Go binaries with CGO_ENABLED=0.
