# mw-workspace-status

Pure Go library and CLI for computing MoonWitness workspace repository status.

## Guarantees

- **Data-Only**: Zero HTTP servers, zero listening ports, zero background daemons.
- **Pure Local Inspection**: Zero network calls, zero `git fetch`, zero repository mutations.
- **Full Isolation**: Uses `go-git` to inspect local `.git` directories and worktrees directly.
- **Windows & Cross-Platform Parity**: Normalized path and remote comparison matching `mw-ws.ps1`.

## Library API

```go
package workspacestatus

func GetWorkspaceStatus(ctx context.Context, manifestPath, workspaceRoot string) (WorkspaceStatus, error)
```

### Models

- `WorkspaceStatus`: Root envelope containing `schemaVersion` ("1.0"), `generatedAt` (RFC3339 UTC), `workspace`, `organization`, `repositories []RepoStatus`, and `summary SummaryCounts`.
- `RepoStatus`: Detailed per-repository status including `repo`, `profile`, `status` (`clean`, `dirty`, `missing`, `mismatch`, `orphan`), `branch`, `head`, `dirtyCount`, `remoteUrl`, `expectedRemote`, `remoteMatch`, `branchMatch`, `manifestBranch`, `port`, `path`.

## CLI Usage

```text
mw-ws-status [flags]

Flags:
  --manifest <path>         Path to workspace.json manifest (default: $MW_WORKSPACE_MANIFEST or computed from workspace root)
  --workspace-root <path>   Workspace root directory (default: $MW_WORKSPACE_ROOT)
  --repos-root <path>       Deprecated alias for --workspace-root
  --json                    Output canonical WorkspaceStatus JSON envelope
```

### Exit Codes

- `0`: Success (dirty, missing, mismatch, and orphan repositories are data states, not execution errors).
- `1`: Flag/usage error.
- `2`: Manifest read/parse/schema validation failure or repository inspection failure.
