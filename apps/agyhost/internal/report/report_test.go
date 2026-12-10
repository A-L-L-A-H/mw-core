package report

import (
	"os"
	"strings"
	"testing"

	"github.com/A-L-L-A-H/mw-agyhost/internal/discovery"
	"github.com/A-L-L-A-H/mw-agyhost/internal/taskos"
)

func TestGenerateAndLatest(t *testing.T) {
	dir := t.TempDir()
	md, html, err := Generate(Input{
		DataDir:   dir,
		Discovery: discovery.DiscoveryState{Services: []discovery.ServiceInfo{}, Warnings: []string{}},
		TaskOS:    taskos.Status{Warnings: []string{}, Checks: map[string]string{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(md); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(html); err != nil {
		t.Fatal(err)
	}
	latest, err := Latest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if latest != md {
		t.Fatalf("latest mismatch %s != %s", latest, md)
	}
	b, err := os.ReadFile(md)
	if err != nil {
		t.Fatal(err)
	}
	for _, section := range []string{"## 1.", "## 9.", "Kill Switch"} {
		if !strings.Contains(string(b), section) {
			t.Fatalf("missing %s", section)
		}
	}
}
