# Deployment

## Supported deployment shape

AGY Host is a per-user Windows 10/11 application. The published release contains `windows_amd64.zip` and `windows_arm64.zip` archives, `checksums.txt`, a cosign signature bundle for the checksums, and CycloneDX/SPDX SBOMs. Each archive contains the three static Go binaries and repository documentation.

No installer `.exe` is published in v1.3.0 because Windows signing secrets are absent. The release workflow still compiles and validates the Inno Setup script, but signing and publishing are skipped so an unsigned installer is never uploaded.

## Archive install

1. Download the archive that matches your CPU architecture and `checksums.txt` from the same release.
2. Verify the SHA-256 hash of the archive against `checksums.txt`.
3. Extract the archive to a folder you control, such as `%LOCALAPPDATA%\Programs\AGY Host`.
4. Run `agy-host.exe`. The tray icon appears and the app prints its loopback UI URL on startup.

The archive also contains `QUICKSTART.txt` with the same steps in plain language, plus `CHANGELOG.md`, `LICENSE`, and the banner asset.

There is no global install hook: no service, no scheduled task, and no `HKCU\...\Run` key. The current installer offers a desktop-shortcut task and an optional per-user `PATH` task; it has no autostart task, and the app never writes a Run key.

## Installer path (when published)

The Inno Setup script builds per-user amd64 and arm64 installers. It installs to `%LOCALAPPDATA%\Programs\A-L-L-A-H\AGY Host` with `PrivilegesRequired=lowest`, optionally adds `agy-hostctl.exe` to the user `PATH`, and leaves `%LOCALAPPDATA%\agy-host\` user data in place on uninstall.

## Service mode

No Windows service mode is shipped. `agy-hostd.exe` is a per-user daemon binary, but in the current build the tray process wires the daemon subsystems in-process. The elevated broker scaffold was removed from release artifacts. Advanced service mode is not implemented.

## Configuration and data

- Configuration: `%LOCALAPPDATA%\agy-host\config\config.json`
- Audit, state, reports, quarantine, and logs: sibling folders under `%LOCALAPPDATA%\agy-host\`
- The directory is created on first run by configuration migration.
- Safety posture is normalised on every load; editing the file cannot enable telemetry, egress, mutations, a widened tier, or non-loopback discovery/chat.

## Upgrade and rollback

1. Stop the tray from its context menu.
2. Keep a copy of `%LOCALAPPDATA%\agy-host\config\config.json`, `audit\`, `reports\`, and `quarantine\`.
3. Replace the binaries with the verified archive for the newer release.
4. Run `agy-hostctl doctor` to check configuration and audit-chain integrity.

If a release has to be withdrawn, restore the old binaries and keep the data directory intact; the audit trail is evidence and should not be rolled back with application files.

## Release verification

`CHANGELOG.md` is the authoritative release history. [Production Release Evidence](../../docs/production-release-evidence.md) holds the verification trail. For install steps aimed at end users, see the [installation manual](../manual/01-install.md).
