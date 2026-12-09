package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/A-L-L-A-H/mw-agyhost/internal/buildinfo"
	"github.com/A-L-L-A-H/mw-agyhost/internal/config"
	"github.com/A-L-L-A-H/mw-agyhost/internal/integrations"
	"github.com/A-L-L-A-H/mw-agyhost/internal/store"
	"github.com/A-L-L-A-H/mw-agyhost/internal/sweeper"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "doctor":
			runDoctor()
			return
		case "mcp":
			runMCP(os.Args[2:])
			return
		case "sweep":
			os.Exit(runSweep(context.Background(), os.Args[2:], os.Stdout, os.Stderr))
		case "help", "-h", "--help":
			usage()
			return
		}
	}
	fmt.Println("agy-hostctl", buildinfo.String())
	usage()
}

func usage() {
	fmt.Println("usage: agy-hostctl doctor")
	fmt.Println("       agy-hostctl mcp [list|capabilities|json]")
	fmt.Println("       agy-hostctl sweep [--audit|--drives|--empire|--watchdog|--scan <dir>|--clean-safe] [--apply --confirm <token>] [--json]")
}

func runDoctor() {
	if err := config.Migrate(); err != nil {
		fmt.Fprintln(os.Stderr, "doctor failed:", err)
		os.Exit(1)
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	fmt.Printf("doctor: OK version=%d safety_tier=%d kill_switch=%t\n", cfg.Version, cfg.Safety.DefaultTier, cfg.Safety.KillSwitch)
	audit := sweeper.BuildAuditReport()
	fmt.Printf("doctor: disk drives=%d critical=%d safe_reclaim=%s\n", len(audit.Drives), audit.CriticalDrives, formatBytes(audit.SafeBytes))
	if err := doctorAudit(); err != nil {
		fmt.Fprintln(os.Stderr, "doctor audit:", err)
		os.Exit(1)
	}
}

// doctorAudit verifies the persisted audit hash chain so doctor reports
// tampering or a corrupted trail instead of silently trusting it.
func doctorAudit() error {
	baseDir, err := config.BaseDir()
	if err != nil {
		return fmt.Errorf("data dir: %w", err)
	}
	log, err := store.NewAuditLog(filepath.Join(baseDir, "audit"))
	if err != nil {
		return fmt.Errorf("open audit log: %w", err)
	}
	line, err := log.Verify()
	if err != nil {
		if errors.Is(err, store.ErrAuditTampered) {
			return fmt.Errorf("audit chain unverifiable at line %d: %w", line, err)
		}
		return err
	}
	fmt.Println("doctor: audit chain verified")
	return nil
}

// runMCP prints the read-only MCP capability view of the local adapters.
// It never mutates state and only probes loopback endpoints.
func runMCP(args []string) {
	mode := "list"
	if len(args) > 0 {
		switch args[0] {
		case "list", "capabilities", "json":
			mode = args[0]
		default:
			fmt.Fprintf(os.Stderr, "unknown mcp mode %q\n", args[0])
			usage()
			os.Exit(2)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	hub := integrations.NewMCPHub(integrations.NewAdapterRegistry())
	_ = hub.RefreshCapabilities(ctx)

	switch mode {
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{
			"adapters":     hub.Registry().ListAdapters(),
			"capabilities": hub.ListAllCapabilities(),
			"updated":      hub.LastUpdate(),
		})
	case "capabilities":
		caps := hub.ListAllCapabilities()
		names := make([]string, 0, len(caps))
		for name := range caps {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			cap := caps[name]
			fmt.Printf("%s: version=%s models=%v\n", cap.Name, cap.Version, cap.Models)
		}
	default:
		for _, name := range hub.Registry().ListAdapters() {
			fmt.Println(name)
		}
	}
}
