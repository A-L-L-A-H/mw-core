package taskos

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReadOnlyAllowlist(t *testing.T) {
	c := NewClient("http://127.0.0.1:1")
	if _, err := c.ReadOnlyGet(context.Background(), "/api/mutate"); err == nil {
		t.Fatal("expected mutation rejection")
	}
}

func TestStatusOfflineHasWarnings(t *testing.T) {
	c := NewClient("http://127.0.0.1:1")
	st := c.Status(context.Background())
	if st.Online {
		t.Fatal("expected offline")
	}
	if len(st.Warnings) == 0 {
		t.Fatal("expected warnings")
	}
}

func TestStatusOnline(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	st := c.Status(context.Background())
	if !st.Online {
		t.Fatal("expected online")
	}
	if st.Checks["healthz"] == "" {
		t.Fatal("healthz check missing")
	}
}
