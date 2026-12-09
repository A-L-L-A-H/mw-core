package discovery

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRadarSaveTwice(t *testing.T) {
	dir := t.TempDir()
	r := NewRadar(dir)
	r.state = DiscoveryState{
		SchemaVersion:  "1",
		GeneratedAt:    time.Now().UTC().Format(time.RFC3339Nano),
		PolicySnapshot: "default",
		Ports:          []int{3425},
		Processes:      []ProcessInfo{{PID: 42, Name: "magpie", Port: 3425}},
		Warnings:       []string{},
	}
	// First save
	if err := r.Save(); err != nil {
		t.Fatal("first save failed:", err)
	}
	// Second save should succeed (overwrite)
	if err := r.Save(); err != nil {
		t.Fatal("second save failed on overwrite:", err)
	}
	// Verify content
	b, err := os.ReadFile(filepath.Join(dir, "state", discoveryFileName))
	if err != nil {
		t.Fatal("discovery.json missing after double save:", err)
	}
	// Should contain the schema version
	var state DiscoveryState
	if err := json.Unmarshal(b, &state); err != nil {
		t.Fatal("unmarshal failed:", err)
	}
	if state.SchemaVersion != "1" {
		t.Fatal("schema version not preserved after double save")
	}
}
