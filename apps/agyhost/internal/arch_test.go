package internal

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestArchitectureBoundaries(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test file")
	}
	root := filepath.Dir(filepath.Dir(thisFile))

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "dist" {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if !strings.HasPrefix(rel, "internal"+string(filepath.Separator)) {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		src := string(b)
		if strings.Contains(src, `"os/exec"`) {
			// Host-discovery components MUST query registry/netstat/schtasks via
			// shell to inspect the local machine. Everything else stays shell-free.
			relSlash := filepath.ToSlash(rel)
			if relSlash != "internal/discovery/radar.go" && relSlash != "internal/discovery/radar_windows.go" {
				t.Errorf("%s: internal packages must not execute shell commands", rel)
			}
		}
		if strings.Contains(src, `github.com/A-L-L-A-H/mw-agyhost/cmd/`) {
			t.Errorf("%s: internal packages must not import cmd packages", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
