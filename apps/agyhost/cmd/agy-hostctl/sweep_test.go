package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/A-L-L-A-H/mw-agyhost/internal/sweeper"
)

func TestRunSweepAuditAndEmpireJSON(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := runSweep(context.Background(), []string{"--audit", "--json"}, &stdout, &stderr); code != 0 {
		t.Fatalf("audit failed (%d): %s", code, stderr.String())
	}
	var audit sweeper.AuditReport
	if err := json.Unmarshal(stdout.Bytes(), &audit); err != nil {
		t.Fatalf("invalid audit JSON: %v", err)
	}

	stdout.Reset()
	stderr.Reset()
	if code := runSweep(context.Background(), []string{"--empire", "--json"}, &stdout, &stderr); code != 0 {
		t.Fatalf("empire failed (%d): %s", code, stderr.String())
	}
	var empire sweeper.EmpireSweepSummary
	if err := json.Unmarshal(stdout.Bytes(), &empire); err != nil {
		t.Fatalf("invalid empire JSON: %v", err)
	}
	if len(empire.Groups) != 5 {
		t.Fatalf("expected 5 empire groups, got %d", len(empire.Groups))
	}
}

func TestRunSweepCleanConfirmationGating(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "temp")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	junk := filepath.Join(target, "cache.bin")
	if err := os.WriteFile(junk, []byte("123456"), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	// Dry-run default never deletes.
	if code := runSweep(context.Background(), []string{"--clean-safe", "--path", target, "--json"}, &stdout, &stderr); code != 0 {
		t.Fatalf("dry-run clean failed (%d): %s", code, stderr.String())
	}
	if _, err := os.Stat(junk); err != nil {
		t.Fatal("dry-run must not delete file")
	}

	// --apply without --confirm must fail closed.
	stdout.Reset()
	stderr.Reset()
	if code := runSweep(context.Background(), []string{"--clean-safe", "--apply", "--path", target}, &stdout, &stderr); code == 0 {
		t.Fatal("expected non-zero exit when --apply lacks --confirm")
	}
	if _, err := os.Stat(junk); err != nil {
		t.Fatal("unconfirmed --apply must not delete file")
	}

	// --apply WITH --confirm removes contents cleanly.
	stdout.Reset()
	stderr.Reset()
	if code := runSweep(context.Background(), []string{"--clean-safe", "--apply", "--confirm", "CONFIRM", "--path", target, "--json"}, &stdout, &stderr); code != 0 {
		t.Fatalf("confirmed clean failed (%d): %s", code, stderr.String())
	}
	if _, err := os.Stat(junk); !os.IsNotExist(err) {
		t.Fatalf("expected junk file removed after confirmed apply, got err=%v", err)
	}
}
