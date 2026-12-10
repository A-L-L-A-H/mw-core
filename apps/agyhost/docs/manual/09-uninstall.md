# Uninstall

## Before you remove it

Two things are worth deciding first:

1. **Do you want to keep your reports?** They are the most human-readable output the app produces and they contain no message text.
2. **Do you want to keep your audit trail?** The audit chain is tamper-evident evidence of what the assistant did and what you approved. It is also the only copy — there is no server-side backup.

To back both up:

```powershell
Copy-Item "$env:LOCALAPPDATA\agy-host\reports" "$env:USERPROFILE\Documents\agy-host-reports" -Recurse
Copy-Item "$env:LOCALAPPDATA\agy-host\audit"   "$env:USERPROFILE\Documents\agy-host-audit"   -Recurse
```

To back up everything:

```powershell
Copy-Item "$env:LOCALAPPDATA\agy-host" "$env:USERPROFILE\Documents\agy-host-backup" -Recurse
```

## Step 1 — Stop the app

Right-click the tray icon and choose **Quit**. This stops the tray process, the web host, and the daemon subsystems.

If the icon is not responding, or you are uninstalling from an archive install, close the process from Task Manager or run:

```powershell
Stop-Process -Name agy-host -ErrorAction SilentlyContinue
```

## Step 2 — Remove the program

### Archive install

Delete the folder you extracted the binaries into:

```powershell
Remove-Item "$env:LOCALAPPDATA\agy-host" -Recurse -Force
```

> **Careful:** this is the same path as the *data* directory when you extracted the archive to `%LOCALAPPDATA%\agy-host`. If your program folder and your data folder are the same directory, deleting it removes your reports and audit log too. Back them up first, or delete only the binaries:
>
> ```powershell
> Remove-Item "$env:LOCALAPPDATA\agy-host\agy-host.exe", "$env:LOCALAPPDATA\agy-host\agy-hostd.exe", "$env:LOCALAPPDATA\agy-host\agy-hostctl.exe" -Force
> ```

If you extracted the archive somewhere else (for example `C:\Tools\agy-host`), delete that folder instead and leave `%LOCALAPPDATA%\agy-host` alone.

### Installer install

Uninstall from **Settings → Apps → Installed apps → A-L-L-A-H AGY Host → Uninstall**. It behaves like any other per-user app.

The uninstaller:

- removes the installed binaries,
- removes the Start Menu entry and, if you created it, the desktop shortcut,
- removes the install folder from your user `PATH` **if** you opted into the "Add agy-hostctl to my PATH" task during install,
- **leaves `%LOCALAPPDATA%\agy-host\` intact** — your reports, audit chain, config, and chat history stay on disk.

The data directory is intentionally not deleted by the uninstaller. Removing it is your decision, not the installer's.

## Step 3 — Remove the data directory (optional)

If you want a completely clean slate:

```powershell
Remove-Item "$env:LOCALAPPDATA\agy-host" -Recurse -Force
```

This removes:

| Folder | Contents |
|---|---|
| `config\` | Your configuration |
| `audit\` | The hash-linked audit trail |
| `state\` | Discovery state, replay store, kill-switch state, chat history |
| `reports\` | Generated daily reports |
| `quarantine\` | Rollback manifests |
| `logs\` | The local log |

**This is irreversible.** The audit chain has no remote copy — once the file is gone, the evidence is gone.

On v1.3.0 there is a second folder to remove, because of the chat-history path inconsistency. Later builds copy the legacy history forward into the hyphenated data directory on startup and leave the old folder untouched, so you can delete it once you have confirmed your sessions still appear in **Settings → Chat History**:

```powershell
Remove-Item "$env:LOCALAPPDATA\AGY Host" -Recurse -Force
```

See [Chat](03-chat.md#chat-history) for details.

## Step 4 — Check for anything left behind

The app writes **nothing** outside its data directory, with one exception: the per-user `PATH` entry, and only if you explicitly opted into the installer's PATH task.

```powershell
# Check the user PATH for a stale agy-host entry.
([Environment]::GetEnvironmentVariable('Path', 'User')) -split ';' | Where-Object { $_ -match 'agy-host' }
```

If it returns a path, remove it:

```powershell
$path = [Environment]::GetEnvironmentVariable('Path', 'User')
$clean = ($path -split ';' | Where-Object { $_ -notmatch 'agy-host' }) -join ';'
[Environment]::SetEnvironmentVariable('Path', $clean, 'User')
```

There is **no Windows service** to remove. There is **no Run key** — the app never writes one, and the installer has no autostart task.

There is also nothing in `%ProgramData%`, nothing in the registry beyond the optional per-user `PATH`, and no scheduled task.

## What is NOT removed

| Thing | Where it is | How to remove it |
|---|---|---|
| Data directory | `%LOCALAPPDATA%\agy-host\` | Delete it manually (Step 3) |
| v1.3.0 chat-history folder | `%LOCALAPPDATA%\AGY Host\` | Delete it manually |
| User `PATH` entry | `HKCU\Environment\Path` | Uninstall removes it if the task was selected; otherwise remove it manually |
| The local providers themselves | Wherever you installed them | Uninstall them from their own apps — AGY Host Assistant never installs or removes them |

## Next

[FAQ](10-faq.md) — common questions.

---

*AGY Host Assistant — local-first host stewardship for Windows. Read-only by default, auditable by design.*
