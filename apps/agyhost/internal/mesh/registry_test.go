package mesh

import (
	"errors"
	"strings"
	"testing"
)

func TestIsLoopbackEndpointAcceptsLoopback(t *testing.T) {
	accepted := []string{
		"127.0.0.1:3425",
		"127.0.0.2:4550",
		"127.255.255.255:65535",
		"[::1]:3425",
		"[::1]:4550",
		"[::1]:65535",
	}
	for _, endpoint := range accepted {
		if !IsLoopbackEndpoint(endpoint) {
			t.Errorf("accepted loopback endpoint rejected: %q", endpoint)
		}
	}
}

func TestIsLoopbackEndpointRejectsUnsafeOrMalformed(t *testing.T) {
	rejected := []string{
		"",
		" ",
		"0.0.0.0:3425",
		"[::]:3425",
		"::",
		"*:3425",
		"localhost:3425",
		"magpie.local:3425",
		"http://127.0.0.1:3425",
		"127.0.0.1",
		"127.0.0.1:",
		"127.0.0.1:0",
		"127.0.0.1:65536",
		"127.0.0.1:-1",
		"127.0.0.1:+3425",
		"127.0.0.1:http",
		"127.0.0.1:3425/path",
		"192.168.1.10:3425",
		"10.0.0.1:4550",
		"172.16.0.1:4550",
		"8.8.8.8:4550",
		"::ffff:127.0.0.1:4550",
		"[::2]:4550",
		"[2001:db8::1]:4550",
		"[fe80::1]:4550",
		"[::1]",
		"::1:4550",
		"[::1%lo]:4550",
		"127.0.0.1:3425 ",
		" 127.0.0.1:3425",
		strings.Repeat("x", DefaultMaxEndpointBytes+1),
	}
	for _, endpoint := range rejected {
		if IsLoopbackEndpoint(endpoint) {
			t.Errorf("unsafe or malformed endpoint accepted: %q", endpoint)
		}
	}
}

func TestRegistryAddEndpointsAndSnapshot(t *testing.T) {
	r := NewRegistry()
	if err := r.Add("magpie", "127.0.0.1:3425"); err != nil {
		t.Fatalf("Add magpie: %v", err)
	}
	if err := r.Add("taskos", "[::1]:4550"); err != nil {
		t.Fatalf("Add taskos: %v", err)
	}

	endpoints := r.Endpoints()
	if len(endpoints) != 2 {
		t.Fatalf("Endpoints length = %d, want 2", len(endpoints))
	}
	got := r.Snapshot()
	if got["magpie"] != "127.0.0.1:3425" {
		t.Errorf("magpie snapshot = %q", got["magpie"])
	}
	if got["taskos"] != "[::1]:4550" {
		t.Errorf("taskos snapshot = %q", got["taskos"])
	}

	got["magpie"] = "8.8.8.8:1"
	if endpoint, ok := r.Get("magpie"); !ok || endpoint != "127.0.0.1:3425" {
		t.Fatalf("snapshot mutation changed registry: %q, %v", endpoint, ok)
	}
}

func TestPackageAndMethodRegisterLoopback(t *testing.T) {
	if err := RegisterLoopback("magpie", "127.0.0.1:3425"); err != nil {
		t.Fatalf("package RegisterLoopback: %v", err)
	}

	r := NewRegistry()
	if err := r.RegisterLoopback("taskos", "[::1]:4550"); err != nil {
		t.Fatalf("method RegisterLoopback: %v", err)
	}
	if err := r.RegisterLoopback("remote", "192.168.1.10:4550"); !errors.Is(err, ErrInvalidEndpoint) {
		t.Fatalf("remote endpoint error = %v, want ErrInvalidEndpoint", err)
	}
}

func TestRegistryRejectsInvalidNamesAndBoundedPayload(t *testing.T) {
	r := NewRegistry(Options{
		MaxEntries:       2,
		MaxNameBytes:     8,
		MaxEndpointBytes: 128,
	})

	if err := r.Add("", "127.0.0.1:1"); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("empty name error = %v", err)
	}
	if err := r.Add(" bad", "127.0.0.1:1"); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("spaced name error = %v", err)
	}
	if err := r.Add("bad/name", "127.0.0.1:1"); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("slash name error = %v", err)
	}
	if err := r.Add("very-long-name", "127.0.0.1:1"); err == nil {
		t.Fatal("oversized name accepted")
	}
	if err := r.Add("a", strings.Repeat("x", 129)); err == nil {
		t.Fatal("oversized endpoint accepted")
	}

	if err := r.Add("a", "127.0.0.1:1"); err != nil {
		t.Fatal(err)
	}
	if err := r.Add("b", "127.0.0.2:2"); err != nil {
		t.Fatal(err)
	}
	if err := r.Add("c", "127.0.0.3:3"); !errors.Is(err, ErrRegistryFull) {
		t.Fatalf("full registry error = %v, want ErrRegistryFull", err)
	}
	if err := r.Add("a", "127.0.0.4:4"); err != nil {
		t.Fatalf("update existing entry: %v", err)
	}
	if len(r.Snapshot()) != 2 {
		t.Fatalf("snapshot exceeded configured entry limit")
	}
}

func TestZeroRegistryAndDeterministicEndpoints(t *testing.T) {
	var r Registry
	if r.Len() != 0 {
		t.Fatal("zero registry has entries")
	}
	if err := r.Add("b", "127.0.0.1:4550"); err != nil {
		t.Fatal(err)
	}
	if err := r.Add("a", "127.0.0.1:3425"); err != nil {
		t.Fatal(err)
	}
	want := []string{"127.0.0.1:3425", "127.0.0.1:4550"}
	got := r.Endpoints()
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Endpoints[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func FuzzLoopbackRegistry(f *testing.F) {
	f.Add("magpie", "127.0.0.1:3425")
	f.Add("taskos", "[::1]:4550")
	f.Add("", "0.0.0.0:0")
	f.Add("bad/name", "http://127.0.0.1:3425")

	f.Fuzz(func(t *testing.T, name, endpoint string) {
		valid := IsLoopbackEndpoint(endpoint)
		if valid && endpoint != strings.TrimSpace(endpoint) {
			t.Fatal("validation inconsistency")
		}

		r := NewRegistry()
		err := r.Add(name, endpoint)
		if err != nil {
			return
		}
		if !IsLoopbackEndpoint(endpoint) {
			t.Fatal("registry accepted a non-loopback endpoint")
		}
		if len(r.Snapshot()) > DefaultMaxEntries {
			t.Fatal("snapshot exceeded entry bound")
		}
	})
}
