# Support

AGY Host Assistant is maintained in the public GitHub repository: [A-L-L-A-H/mw-agyhost](https://github.com/A-L-L-A-H/mw-agyhost).

There is no private support inbox, paid support channel, or phone contact. Use the repository channels below so answers remain discoverable for other users.

| Need | Channel | What to include |
|---|---|---|
| Usage question or setup help | [GitHub Discussions](https://github.com/A-L-L-A-H/mw-agyhost/discussions) | Windows version, CPU architecture, app version, and what you expected |
| Bug report | [GitHub Issues](https://github.com/A-L-L-A-H/mw-agyhost/issues) | Steps to reproduce, expected vs actual behaviour, and redacted logs |
| Suspected security vulnerability | Private report at [Security Advisories → Report a vulnerability](https://github.com/A-L-L-A-H/mw-agyhost/security/advisories/new) | Do **not** open a public issue; see [Security Policy](SECURITY.md) |

## Before opening a bug

Run these commands and include their redacted output:

```powershell
agy-hostctl doctor
Get-FileHash (Join-Path $env:LOCALAPPDATA 'agy-host\config\config.json') -Algorithm SHA256
```

Include the app version shown by `agy-hostctl --version` if that command is available in your build, plus the relevant lines from `%LOCALAPPDATA%\agy-host\logs\`. Redact tokens, passwords, user-specific paths, and any private model names before posting.

## What the maintainers can help with

- Installation, checksum verification, and first-run failures
- Configuration and fail-closed behaviour
- Chat provider discovery and loopback-only validation
- Approval, kill-switch, audit-chain, and doctor errors
- Accessibility and theme problems in the local WebHost
- Build and release pipeline questions

## What is not supported

- Cloud-hosted model accounts or remote API credentials
- Central fleet management, remote policy, or Windows service deployment
- Data recovery from a deleted `%LOCALAPPDATA%\agy-host\` directory

For everyday instructions, start with the [User Manual](docs/manual/00-overview.md).
