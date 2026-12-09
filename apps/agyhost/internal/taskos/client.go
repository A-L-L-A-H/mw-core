package taskos

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Status struct {
	Online   bool              `json:"online"`
	Endpoint string            `json:"endpoint"`
	Port     int               `json:"port"`
	StalePID bool              `json:"stale_pid"`
	PIDFile  string            `json:"pid_file,omitempty"`
	PIDPort  int               `json:"pid_port,omitempty"`
	Warnings []string          `json:"warnings"`
	Snapshot map[string]any    `json:"snapshot,omitempty"`
	Checks   map[string]string `json:"checks"`
}

type Client struct {
	baseURL string
	http    *http.Client
}

func NewClient(baseURL string) *Client {
	if baseURL == "" {
		baseURL = "http://127.0.0.1:4550"
	}
	return &Client{baseURL: strings.TrimSuffix(baseURL, "/"), http: &http.Client{Timeout: 3 * time.Second}}
}

var safeEndpoints = []string{
	"/healthz",
	"/.well-known/mw-capabilities",
	"/api/snapshot",
	"/api/policy",
	"/api/registry",
	"/api/proofs",
	"/api/graph",
	"/api/impact",
	"/api/swarm",
	"/api/mesh",
}

func (c *Client) ReadOnlyGet(ctx context.Context, path string) ([]byte, error) {
	found := false
	for _, safe := range safeEndpoints {
		if path == safe {
			found = true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("endpoint %s is not in read-only allowlist", path)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("taskos returned %d for %s", resp.StatusCode, path)
	}
	buf := make([]byte, 0, 8192)
	dec := json.NewDecoder(resp.Body)
	var v any
	if err := dec.Decode(&v); err == nil {
		b, _ := json.Marshal(v)
		return b, nil
	}
	return buf, nil
}

func (c *Client) Status(ctx context.Context) Status {
	st := Status{Endpoint: c.baseURL, Port: 4550, Warnings: []string{}, Checks: map[string]string{}}
	// check port
	resp, err := c.http.Get(c.baseURL + "/healthz")
	if err != nil {
		st.Warnings = append(st.Warnings, "TaskOS offline: "+err.Error())
		st.Checks["healthz"] = "offline"
		checkStalePID(&st)
		return st
	}
	_ = resp.Body.Close()
	st.Online = resp.StatusCode < 500
	st.Checks["healthz"] = fmt.Sprintf("HTTP %d", resp.StatusCode)
	checkStalePID(&st)
	if st.Online {
		if b, err := c.ReadOnlyGet(ctx, "/api/snapshot"); err == nil {
			_ = json.Unmarshal(b, &st.Snapshot)
			st.Checks["snapshot"] = "ok"
		} else {
			st.Checks["snapshot"] = err.Error()
		}
	}
	return st
}

func checkStalePID(st *Status) {
	base, err := os.UserHomeDir()
	if err != nil {
		return
	}
	pidPath := filepath.Join(base, ".plan-taskos", "taskos.pid")
	st.PIDFile = pidPath
	b, err := os.ReadFile(pidPath)
	if err != nil {
		return
	}
	parts := strings.Fields(string(b))
	if len(parts) >= 2 {
		st.PIDPort = atoi(parts[1])
		if st.PIDPort != 4550 {
			st.StalePID = true
			st.Warnings = append(st.Warnings, fmt.Sprintf("Stale PID file: port %d (expected 4550)", st.PIDPort))
		}
	}
}

func atoi(s string) int {
	var n int
	for _, r := range s {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return n
}
