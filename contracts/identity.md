# mw-rid Identity Contract (mw-core)

**Derived from:** `Z:\repo\mw-rid` Hono/OIDC Cloudflare Worker implementation (`apps/id/src/worker.ts`, `apps/id/src/app.ts`) and `workspace.json` service metadata.

**Profile:** `id`  
**Port:** `4480` (local Node mode) / Cloudflare Worker edge HTTPS (`wrangler.toml`)  
**Stack:** `TypeScript/Node` (`Hono` + `Cloudflare Workers` + `D1` + `Node 24` local test parity)  
**Pillar:** Sovereign Identity Provider (OIDC/PKCE)

## OIDC & Health Endpoints

| Endpoint | Method | Path | Description |
|---|---|---|---|
| `.well-known/openid-configuration` | `GET` | `/.well-known/openid-configuration` | OIDC discovery document |
| `jwks` | `GET` | `/jwks` | JSON Web Key Set for token verification |
| `auth` | `GET` | `/auth` | Authorization endpoint (mandatory PKCE `S256`) |
| `token` | `POST` | `/token` | Token endpoint (`authorization_code`, `refresh_token`, `client_credentials`) |
| `me` | `GET` | `/me` | Userinfo endpoint |
| `token/revocation` | `POST` | `/token/revocation` | Token & grant-family revocation |
| `/health` | `GET` | `/health` | Liveness check |
| `/readyz` | `GET` | `/readyz` | Readiness check (`SELECT 1` against D1/SQLite) |

## Authentication Contracts

- **Mandatory PKCE** `S256` for public clients
- **Exact redirect URI** allowlist (`MW_RID_CLIENTS_JSON` overrides defaults in production)
- **Rotating refresh tokens** with atomic replay detection and full `grant_id` family revocation
- **`client_credentials`** machine grants supported
- **Asymmetric RS256 signing only** (fails closed in `NODE_ENV=production` without `MW_RID_SIGNING_KEY_PEM`)

## Bootstrap (Platform Owner Onboarding)

- `POST /api/bootstrap` — atomic one-time Platform Owner bootstrap (`UPDATE bootstrap_state ... WHERE consumed_at IS NULL`)
  - Requires `setupSecret`, `username`, `password` (min 8 chars), optional `email`
  - SHA-256 verifier hash, disabled immediately on first use
  - Returns: `{ sub, username, role, status }`
  - Idempotent: returns `409 bootstrap_consumed` on second call

## Identity & Operator API

Routes mutating accounts, principals, outbox acks, signing keys, tenant API keys, and JTI revocations require `Authorization: Bearer <MW_RID_ADMIN_SECRET>` (fail-closed in `production` if `MW_RID_ADMIN_SECRET` is unset):

| Endpoint | Method | Description |
|---|---|---|
| `/api/accounts` | `POST` | Creates active account with scrypt salted password hash |
| `/api/service-principals` | `POST` | Registers OAuth2 `client_credentials` machine clients |
| `/api/outbox` | `GET` | Lists transactional `identity_outbox` events |
| `/api/outbox/:id/ack` | `POST` | Acks an outbox event |
| `/api/keys` / `/api/keys/rotate` / `/api/keys/expire-grace` | `GET`/`POST` | Dual-`kid` RS256 rotation persisted via D1 `signing_keys` |
| `/api/revocations` / `/api/revocations/check` | `GET`/`POST` | JTI revocation & cursor delta sync |
| `/api/tenants/:tenantId/api-keys` / `/api/api-keys/verify` | `GET`/`POST` | Tenant-scoped API keys |
| `/api/auth/otp/*` & `/api/auth/google/*` | `GET`/`POST` | Email OTP (D1 nonce replay prevention) & Google OAuth |

## Token Verification (`@moonwitness/rid-sdk`)

- `verifyAccessToken({ token, issuer, audience, jwksUri })` — enforces `iss`, `aud`, `exp`, algorithm allowlist (`RS256`..`EdDSA`), rejects OIDC ID tokens
- `createPkcePair()` & `buildAuthorizationUrl(...)` — Web-Standard (zero `node:crypto`) PKCE `S256` helpers for `mw-board`, `mw-echo`, `mw-mylove`
- Zero private keys — resource-server verification only

## Cloudflare Worker Bindings & Secrets

- `DB` — Cloudflare D1 database (`migrations/0001_init.sql`)
- `MW_RID_ISSUER` — canonical HTTPS issuer URL (e.g. `https://id.<MW_DOMAIN>`)
- `MW_RID_DEFAULT_AUDIENCE` — default access-token audience (`urn:moonwitness:api`)
- `MW_RID_ADMIN_SECRET` — bearer secret protecting operator/admin APIs (required in production)
- `MW_RID_BOOTSTRAP_SECRET` — one-time Platform Owner bootstrap setup secret
- `MW_RID_COOKIE_SECRET` / `MW_RID_KEY_ENCRYPTION_KEY` — signing/sealing secrets for rotated JWKs in D1
- `MW_RID_SIGNING_KEY_PEM` — RS256 PKCS#8 PEM signing key (required in production)
- `MW_RID_OTP_SECRET` — HMAC secret for Email OTP tokens (required in production)
