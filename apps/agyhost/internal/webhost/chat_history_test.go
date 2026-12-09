package webhost

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/A-L-L-A-H/mw-agyhost/internal/config"
)

// setChatHistoryHome points the application data directory at a temporary
// location for the duration of the test. config.BaseDir reads LOCALAPPDATA on
// Windows and the user config dir (XDG_CONFIG_HOME) elsewhere, so the
// platform-appropriate variable is set in both cases. Without this the tests
// would write into the real user profile.
func setChatHistoryHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	return dir
}

func TestChatHistoryFileUsesConfiguredDataDir(t *testing.T) {
	home := setChatHistoryHome(t)

	base, err := config.BaseDir()
	if err != nil {
		t.Fatalf("config.BaseDir: %v", err)
	}
	want := filepath.Join(base, "state", "chat-history.jsonl")
	if got := chatHistoryFile(); got != want {
		t.Fatalf("chatHistoryFile() = %q, want %q", got, want)
	}
	if !strings.Contains(chatHistoryFile(), "agy-host") {
		t.Fatalf("chatHistoryFile() = %q, want it inside the agy-host data dir", chatHistoryFile())
	}
	if strings.Contains(chatHistoryFile(), "AGY Host") {
		t.Fatalf("chatHistoryFile() = %q still uses the legacy spaced directory name", chatHistoryFile())
	}
	if !strings.HasPrefix(chatHistoryFile(), home) {
		t.Fatalf("chatHistoryFile() = %q is not inside the temporary home %q", chatHistoryFile(), home)
	}
}

func TestChatHistoryWritesInsideDataDirAndNotLegacyFolder(t *testing.T) {
	home := setChatHistoryHome(t)

	mgr := &chatSessionMgr{}
	if err := mgr.AddSession(Session{ConversationID: "c1", Model: "m1", Backend: "magpie"}); err != nil {
		t.Fatalf("AddSession: %v", err)
	}

	base, err := config.BaseDir()
	if err != nil {
		t.Fatalf("config.BaseDir: %v", err)
	}
	wantPath := filepath.Join(base, "state", "chat-history.jsonl")
	if _, err := os.Stat(wantPath); err != nil {
		t.Fatalf("expected history file at %q: %v", wantPath, err)
	}

	legacy := filepath.Join(home, "AGY Host")
	if _, err := os.Stat(legacy); err == nil {
		t.Fatalf("legacy spaced directory %q must not be created", legacy)
	}
}

func TestChatHistoryMigratesLegacySpacedDirectory(t *testing.T) {
	home := setChatHistoryHome(t)

	legacyDir := filepath.Join(home, "AGY Host", "state")
	if err := os.MkdirAll(legacyDir, 0o700); err != nil {
		t.Fatalf("create legacy dir: %v", err)
	}
	legacyFile := filepath.Join(legacyDir, "chat-history.jsonl")
	legacyContent := `{"conversation_id":"legacy-1","model":"m","backend":"magpie"}` + "\n"
	if err := os.WriteFile(legacyFile, []byte(legacyContent), 0o600); err != nil {
		t.Fatalf("write legacy file: %v", err)
	}

	base, err := config.BaseDir()
	if err != nil {
		t.Fatalf("config.BaseDir: %v", err)
	}
	wantPath := filepath.Join(base, "state", "chat-history.jsonl")
	if _, err := os.Stat(wantPath); err == nil {
		t.Fatalf("precondition failed: %q already exists", wantPath)
	}

	migrateLegacyHistory()

	data, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatalf("expected migrated history at %q: %v", wantPath, err)
	}
	if string(data) != legacyContent {
		t.Fatalf("migrated content = %q, want %q", string(data), legacyContent)
	}
	// The legacy file must not be destroyed by the migration.
	if _, err := os.Stat(legacyFile); err != nil {
		t.Fatalf("legacy history must be left on disk: %v", err)
	}
}

func TestChatHistoryMigrationNeverOverwritesExistingHistory(t *testing.T) {
	home := setChatHistoryHome(t)

	legacyDir := filepath.Join(home, "AGY Host", "state")
	if err := os.MkdirAll(legacyDir, 0o700); err != nil {
		t.Fatalf("create legacy dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "chat-history.jsonl"), []byte("{\"conversation_id\":\"legacy\"}\n"), 0o600); err != nil {
		t.Fatalf("write legacy file: %v", err)
	}

	base, err := config.BaseDir()
	if err != nil {
		t.Fatalf("config.BaseDir: %v", err)
	}
	wantPath := filepath.Join(base, "state", "chat-history.jsonl")
	if err := os.MkdirAll(filepath.Dir(wantPath), 0o700); err != nil {
		t.Fatalf("create current dir: %v", err)
	}
	current := `{"conversation_id":"current"}` + "\n"
	if err := os.WriteFile(wantPath, []byte(current), 0o600); err != nil {
		t.Fatalf("write current file: %v", err)
	}

	migrateLegacyHistory()

	data, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatalf("read current file: %v", err)
	}
	if string(data) != current {
		t.Fatalf("existing history was overwritten: got %q want %q", string(data), current)
	}
}

func TestChatSessionsUpsertByConversationID(t *testing.T) {
	setChatHistoryHome(t)
	mgr := &chatSessionMgr{}

	first := Session{ConversationID: "c1", Model: "m1", Backend: "magpie", URL: "http://127.0.0.1:3425/v1", Port: 3425}
	if err := mgr.AddSession(first); err != nil {
		t.Fatalf("AddSession first: %v", err)
	}
	second := Session{ConversationID: "c1", Model: "m2", Backend: "magpie", URL: "http://127.0.0.1:3425/v1", Port: 3425}
	if err := mgr.AddSession(second); err != nil {
		t.Fatalf("AddSession second: %v", err)
	}

	sessions := mgr.Sessions()
	if len(sessions) != 1 {
		t.Fatalf("expected one session per conversation ID, got %d", len(sessions))
	}
	if sessions[0].Model != "m2" {
		t.Fatalf("expected upsert to keep the newest model, got %q", sessions[0].Model)
	}
	if sessions[0].CreatedAt == "" || sessions[0].LastAccessed == "" {
		t.Fatalf("expected timestamps to be filled in, got %+v", sessions[0])
	}

	loaded := LoadSessions()
	if len(loaded) != 1 || loaded[0].Model != "m2" {
		t.Fatalf("expected persisted upsert, got %+v", loaded)
	}
}

func TestChatSessionsCapAndRedact(t *testing.T) {
	setChatHistoryHome(t)
	mgr := &chatSessionMgr{}

	for i := 0; i < maxChatSessions+5; i++ {
		conf := Session{
			ConversationID: fmt.Sprintf("c%02d", i),
			Model:          "m",
			URL:            "http://127.0.0.1:11434/v1?token=super-secret-value",
		}
		if err := mgr.AddSession(conf); err != nil {
			t.Fatalf("AddSession %d: %v", i, err)
		}
	}

	sessions := mgr.Sessions()
	if len(sessions) != maxChatSessions {
		t.Fatalf("expected cap of %d sessions, got %d", maxChatSessions, len(sessions))
	}
	if sessions[0].ConversationID != "c05" {
		t.Fatalf("expected oldest entries dropped first, first is %q", sessions[0].ConversationID)
	}
	for _, s := range sessions {
		if strings.Contains(s.URL, "super-secret-value") {
			t.Fatalf("secret survived in memory: %q", s.URL)
		}
	}

	raw, err := os.ReadFile(chatHistoryFile())
	if err != nil {
		t.Fatalf("read history file: %v", err)
	}
	if strings.Contains(string(raw), "super-secret-value") {
		t.Fatal("secret survived in the JSONL history file")
	}
	if !strings.Contains(string(raw), "[REDACTED]") {
		t.Fatalf("expected redaction marker in history file, got %q", string(raw))
	}
}

func TestChatSessionsRemove(t *testing.T) {
	setChatHistoryHome(t)
	mgr := &chatSessionMgr{}
	if err := mgr.AddSession(Session{ConversationID: "keep", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	if err := mgr.AddSession(Session{ConversationID: "drop", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	if err := mgr.RemoveSession("drop"); err != nil {
		t.Fatalf("RemoveSession: %v", err)
	}
	sessions := mgr.Sessions()
	if len(sessions) != 1 || sessions[0].ConversationID != "keep" {
		t.Fatalf("unexpected sessions after remove: %+v", sessions)
	}
	loaded := LoadSessions()
	if len(loaded) != 1 || loaded[0].ConversationID != "keep" {
		t.Fatalf("unexpected persisted sessions after remove: %+v", loaded)
	}
}

func TestRedactSecretValues(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"query token", "http://127.0.0.1:1/v1?token=abc123&x=1", "http://127.0.0.1:1/v1?token=[REDACTED]&x=1"},
		{"json api key", `{"api_key":"sk-live-123"}`, `{"api_key":"[REDACTED]"}`},
		{"bearer", "Authorization: Bearer abc.def.ghi", "Authorization: Bearer [REDACTED]"},
		{"benign", "http://127.0.0.1:11434/v1", "http://127.0.0.1:11434/v1"},
		{"empty", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := RedactSecretValues(tc.in); got != tc.want {
				t.Fatalf("RedactSecretValues(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
