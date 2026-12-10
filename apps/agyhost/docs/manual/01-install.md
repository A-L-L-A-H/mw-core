# Install

> **New here?** Go to [Overview](00-overview.md) first, then come back.

## Requirements

| Requirement | Detail |
|---|---|
| OS | Windows 10 or Windows 11 (64-bit) |
| Architecture | `amd64` (Intel/AMD) or `arm64` (Windows on ARM) |
| Runtime | None. The binaries are statically built with `CGO_ENABLED=0` — no Go runtime, no .NET, no Python |
| Privileges | None. The app runs as your own user; it never requests elevation |
| Disk | A few megabytes for the program, plus whatever the reports and audit log grow to |

## Step 1 — Pick your architecture

Check **Settings → System → About → System type**. If it says "64-bit processor based on x64" you want `amd64`. If it says "ARM-based PC" you want `arm64`.

## Step 2 — Download the release

Go to [GitHub Releases](https://github.com/A-L-L-A-H/mw-agyhost/releases/latest) and download **both** of these into the same folder:

| File | What it is |
|---|---|
| `mw-agyhost_<version>_windows_amd64.zip` **or** `mw-agyhost_<version>_windows_arm64.zip` | The program (pick one — your architecture) |
| `checksums.txt` | SHA-256 hashes for every published asset |

Also published with each release:

| File | What it is |
|---|---|
| `checksums.txt.sigstore.json` | Keyless [cosign](https://github.com/sigstore/cosign) signature over `checksums.txt` |
| `*.cdx.json`, `*.spdx.json` | CycloneDX and SPDX SBOMs (bill of materials) for each archive |

> **No installer `.exe` in v1.3.0.** The release pipeline builds and validates an installer, but it only publishes one when Windows code-signing secrets are configured. v1.3.0 shipped without those secrets, so **no installer was uploaded** — an unsigned installer is never published. Install from the verified archive. See [Installer](#installer-when-available) for what happens once a signed installer ships.

## Step 3 — Verify the checksum (do not skip this)

```powershell
# Hash the archive you downloaded.
Get-FileHash .\mw-agyhost_<version>_windows_amd64.zip -Algorithm SHA256

# Find the matching line in checksums.txt.
Select-String -Path .\checksums.txt -Pattern "amd64.zip$"
```

The two hashes must match **exactly**. If they do not, delete the archive and download it again — do not run a mismatched binary.

Optionally, verify the signature over `checksums.txt` itself (requires [cosign](https://github.com/sigstore/cosign)):

```powershell
cosign verify-blob `
  --bundle checksums.txt.sigstore.json `
  --certificate-identity-regexp 'https://github.com/A-L-L-A-H/mw-agyhost/.github/workflows/release.yml@refs/heads/main' `
  --certificate-oidc-issuer https://token.actions.githubusercontent.com `
  checksums.txt
```

## Step 4 — Extract

```powershell
Expand-Archive .\mw-agyhost_<version>_windows_amd64.zip -DestinationPath "$env:LOCALAPPDATA\agy-host"
```

The archive contains three binaries:

| File | What it does |
|---|---|
| `agy-host.exe` | The tray application. This is the one you run. |
| `agy-hostd.exe` | The daemon entrypoint: it runs the radar, scheduler, report generator, and audit log when started on its own. The tray host wires the same subsystems in-process today. |
| `agy-hostctl.exe` | The command-line tool (`doctor`, `mcp`) |

It also contains `QUICKSTART.txt` (the same steps in plain language), `CHANGELOG.md`, `LICENSE`, and the banner asset.

> **Note:** `%LOCALAPPDATA%\agy-host` is both the recommended program folder **and** the app's data directory. They are the same path in this layout, so keep a copy of `config\`, `audit\`, `reports\`, and `quarantine\` before you replace the folder with a newer release.

## Step 5 — Run it

```powershell
& "$env:LOCALAPPDATA\agy-host\agy-host.exe"
```

A coloured icon appears in your system tray. Continue with [First Run](02-first-run.md).

> **Single instance.** Only one `agy-host.exe` runs at a time. Starting a second one prints `agy-host is already running` and exits without disturbing the first.

## Installer (when available)

The repository ships an Inno Setup script at `deploy/inno/agyhost.iss` that produces `mw-agyhost-setup-<version>-windows-<arch>.exe`. When a release publishes one:

- It is **strictly per-user**: `PrivilegesRequired=lowest`, installed to `%LOCALAPPDATA%\Programs\A-L-L-A-H\AGY Host`.
- It creates a Start Menu entry and an **optional** desktop shortcut (unchecked by default).
- It registers **no Windows service** and writes **no Run key**.
- It offers an optional **"Add agy-hostctl to my PATH (current user)"** task (unchecked by default). Uninstall removes that PATH segment.
- It has **no autostart task** in this build, so it never starts the app at sign-in.
- It launches `agy-host.exe` after install.
- It shows `checksums.txt` on the "finish" page.

Because installers are only published once Windows code-signing secrets are configured, **check the release page for the asset before assuming it exists**. If it is not there, use the archive.

## Build from source

```powershell
$env:CGO_ENABLED = '0'
go build ./...
go test ./...
```

The three binaries land in the repository root. For release-shaped output, use the flags the release pipeline uses:

```powershell
go build -trimpath -ldflags "-s -w -H=windowsgui" -o agy-host.exe ./cmd/agy-host
```

`-H=windowsgui` suppresses the console window for the tray app.

## Optional: put `agy-hostctl` on your PATH

If you want `agy-hostctl doctor` to work from any terminal, add the install folder to your user PATH:

```powershell
$current = [Environment]::GetEnvironmentVariable('Path', 'User')
[Environment]::SetEnvironmentVariable('Path', "$current;$env:LOCALAPPDATA\agy-host", 'User')
```

Or use the installer's optional PATH task when an installer is available.

## Next

[First Run](02-first-run.md) — what the tray icon means and where your data lives.

---

*AGY Host Assistant — local-first host stewardship for Windows. Read-only by default, auditable by design.*
