# mw-core — MoonWitness Go 1.27 Sovereign Monorepo

Unified Go workspace (`go.work`) housing MoonWitness's heavy/realtime Go engines, shipped as **independent Coolify Docker containers** with shared OIDC authentication and a unified React 19 App Switcher.

| App / Package | Purpose | Deployment Artifact |
|---|---|---|
| `apps/doodlebook` | Sovereign Dev, Git HTTP/SSH, Workflows, Webhook Broker, Vault/TOTP, AI Router, OIDC SSO, 24-Agent Leases/MCP | `Dockerfile.doodlebook` |
| `apps/isp` | ToughRADIUS-grade Go RADIUS (`1812/1813/3799/2083`), MikroTik/Cisco/Huawei VSA, TR-069, Vouchers, FTTx, Outages | `Dockerfile.isp` |
| `apps/agyhost` | Windows Local-AI Companion & R0–R4 Disk Sweeper | Windows binary + CLI |
| `pkg/mwauth` | Shared RS256 OIDC JWKS verifier | Go workspace module |
| `contracts/isp` | ISP control contract test fixtures | Integration contracts |
