package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIFlags_ExitCode1(t *testing.T) {
	// Unknown flag
	code := run([]string{"--unknown-flag"})
	if code != 1 {
		t.Errorf("exit code = %d, want 1 for unknown flag", code)
	}

	// Missing manifest when no env var or default file exists
	origEnv := os.Getenv("MW_WORKSPACE_MANIFEST")
	defer os.Setenv("MW_WORKSPACE_MANIFEST", origEnv)
	os.Unsetenv("MW_WORKSPACE_MANIFEST")

	code = run([]string{"--manifest", ""})
	if code != 1 {
		t.Errorf("exit code = %d, want 1 for empty manifest", code)
	}
}

func TestCLIFlags_ExitCode2(t *testing.T) {
	// Manifest file does not exist
	code := run([]string{"--manifest", "nonexistent-workspace.json"})
	if code != 2 {
		t.Errorf("exit code = %d, want 2 for missing file", code)
	}
}

func TestCLIFlags_ExitCode0(t *testing.T) {
	tmpDir := t.TempDir()
	manifestPath := filepath.Join(tmpDir, "workspace.json")
	manifestData := `{
		"schemaVersion": "1.1.0",
		"workspace": "test",
		"organization": "org",
		"repositories": []
	}`
	if err := os.WriteFile(manifestPath, []byte(manifestData), 0644); err != nil {
		t.Fatal(err)
	}

	// Run with --manifest and --workspace-root
	code := run([]string{
		"--manifest", manifestPath,
		"--workspace-root", tmpDir,
	})
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}

	// Run with --repos-root alias
	code = run([]string{
		"--manifest", manifestPath,
		"--repos-root", tmpDir,
	})
	if code != 0 {
		t.Errorf("exit code = %d, want 0 for --repos-root alias", code)
	}

	// Capture JSON output
	rescueStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	code = run([]string{
		"--manifest", manifestPath,
		"--workspace-root", tmpDir,
		"--json",
	})

	w.Close()
	out, _ := io.ReadAll(r)
	os.Stdout = rescueStdout

	if code != 0 {
		t.Errorf("exit code = %d, want 0 for --json", code)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("JSON parse error: %v, raw output: %s", err, string(out))
	}
	if parsed["schemaVersion"] != "1.0" {
		t.Errorf("schemaVersion = %v, want 1.0", parsed["schemaVersion"])
	}
	if !strings.Contains(string(out), `"repositories": []`) {
		t.Errorf("expected empty array in JSON: %s", string(out))
	}
}
