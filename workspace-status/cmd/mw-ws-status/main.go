package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"text/tabwriter"

	workspacestatus "github.com/A-L-L-A-H/mw-workspace-status"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet("mw-ws-status", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	var (
		manifestFlag      string
		workspaceRootFlag string
		reposRootFlag     string
		jsonFlag          bool
	)

	fs.StringVar(&manifestFlag, "manifest", "", "Path to workspace.json manifest (default: $MW_WORKSPACE_MANIFEST)")
	fs.StringVar(&workspaceRootFlag, "workspace-root", "", "Workspace root directory (default: $MW_WORKSPACE_ROOT)")
	fs.StringVar(&reposRootFlag, "repos-root", "", "Deprecated alias for --workspace-root")
	fs.BoolVar(&jsonFlag, "json", false, "Output JSON instead of tabular text")

	if err := fs.Parse(args); err != nil {
		return 1
	}

	manifestPath := manifestFlag
	if manifestPath == "" {
		manifestPath = os.Getenv("MW_WORKSPACE_MANIFEST")
	}

	workspaceRoot := workspaceRootFlag
	if workspaceRoot == "" {
		workspaceRoot = reposRootFlag
	}
	if workspaceRoot == "" {
		workspaceRoot = os.Getenv("MW_WORKSPACE_ROOT")
	}

	if manifestPath == "" {
		// Attempt common default locations
		candidates := []string{
			"workspace.json",
			filepath.Join("workspace-kit", "workspace.json"),
			filepath.Join("mw-core", "workspace-kit", "workspace.json"),
		}
		if workspaceRoot != "" {
			candidates = append([]string{
				filepath.Join(workspaceRoot, "mw-core", "workspace-kit", "workspace.json"),
				filepath.Join(workspaceRoot, "workspace.json"),
			}, candidates...)
		}
		for _, c := range candidates {
			if _, err := os.Stat(c); err == nil {
				manifestPath = c
				break
			}
		}
	}

	if manifestPath == "" {
		fmt.Fprintln(os.Stderr, "Error: manifest path must be specified via --manifest or $MW_WORKSPACE_MANIFEST")
		return 1
	}

	absManifest, err := filepath.Abs(filepath.Clean(manifestPath))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error resolving manifest path: %v\n", err)
		return 2
	}
	manifestPath = absManifest

	if workspaceRoot == "" {
		// Default: 2 levels up from manifest directory (workspace-kit -> mw-core -> workspace root)
		workspaceRoot = filepath.Clean(filepath.Join(filepath.Dir(manifestPath), "..", ".."))
	}

	absWorkspaceRoot, err := filepath.Abs(filepath.Clean(workspaceRoot))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error resolving workspace root: %v\n", err)
		return 2
	}
	workspaceRoot = absWorkspaceRoot

	ctx := context.Background()
	wsStatus, err := workspacestatus.GetWorkspaceStatus(ctx, manifestPath, workspaceRoot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting workspace status: %v\n", err)
		return 2
	}

	if jsonFlag {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(wsStatus); err != nil {
			fmt.Fprintf(os.Stderr, "Error marshaling JSON: %v\n", err)
			return 2
		}
		return 0
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "REPO\tPROFILE\tSTATUS\tBRANCH\tHEAD\tDIRTY\tREMOTE-MATCH\tBRANCH-MATCH")
	for _, r := range wsStatus.Repositories {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%d\t%t\t%t\n",
			r.Repo, r.Profile, r.Status, r.Branch, r.Head, r.DirtyCount, r.RemoteMatch, r.BranchMatch)
	}
	w.Flush()

	return 0
}
