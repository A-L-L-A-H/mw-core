package webhost

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/A-L-L-A-H/mw-agyhost/internal/config"
)

// maxChatSessions caps the on-disk history so a long-lived install cannot grow
// the JSONL file without bound. Oldest entries are dropped first.
const maxChatSessions = 50

// Session represents one chat conversation: the model configuration that was
// used plus the timestamps the UI displays. Message text is never stored.
type Session struct {
	ConversationID string `json:"conversation_id"`
	Model          string `json:"model"`
	Backend        string `json:"backend"` // magpie, ollama, lmstudio
	URL            string `json:"url"`
	Port           int    `json:"port"`
	QuietHours     bool   `json:"quiet_hours"`
	CreatedAt      string `json:"created_at"`
	LastAccessed   string `json:"last_accessed"`
}

// errNoChatHistoryDir is returned when the application data directory cannot
// be resolved, so the history file is never written to an arbitrary location.
var errNoChatHistoryDir = errors.New("application data directory unavailable")

// chatHistoryDir resolves the chat-history directory from the single data-dir
// source of truth (config.BaseDir) so the JSONL history always lives inside the
// application data directory. The previous hard-coded "AGY Host" literal (with a
// space) resolved to a DIFFERENT Windows directory than config/data/audit/report
// state, scattering chat history outside the app's own tree.
func chatHistoryDir() (string, error) {
	base, err := config.BaseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "state"), nil
}

func chatHistoryFile() string {
	dir, err := chatHistoryDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "chat-history.jsonl")
}

// legacyChatHistoryFile returns the path used by v1.3.0 and earlier, where the
// history file was written to a sibling "AGY Host" directory instead of the
// application data directory. It is used only to migrate existing history
// forward; nothing is ever written there again.
func legacyChatHistoryFile() string {
	home := os.Getenv("LOCALAPPDATA")
	if home == "" {
		home = os.Getenv("USERPROFILE")
	}
	if home == "" {
		return ""
	}
	return filepath.Join(home, "AGY Host", "state", "chat-history.jsonl")
}

// migrateLegacyHistory moves any chat history left behind by the old spaced
// directory into the application data directory. It is best effort: a missing
// legacy file is the normal case and is not an error. The legacy file is left
// on disk untouched so no user data is ever destroyed by an upgrade.
func migrateLegacyHistory() {
	legacy := legacyChatHistoryFile()
	if legacy == "" {
		return
	}
	current := chatHistoryFile()
	if current == "" || legacy == current {
		return
	}
	if _, err := os.Stat(current); err == nil {
		// The new location already holds history: never merge or overwrite.
		return
	}
	data, err := os.ReadFile(legacy)
	if err != nil || len(data) == 0 {
		return
	}
	if err := os.MkdirAll(filepath.Dir(current), 0o700); err != nil {
		return
	}
	if err := os.WriteFile(current, data, 0o600); err != nil {
		return
	}
}

// LoadSessions reads all chat session entries from the JSONL history file. A
// missing or corrupted file yields the entries decoded so far, never an error:
// history is a convenience, not a correctness requirement.
func LoadSessions() []Session {
	f, err := os.Open(chatHistoryFile())
	if err != nil {
		return nil
	}
	defer f.Close()

	var entries []Session
	dec := json.NewDecoder(f)
	for {
		var s Session
		if err := dec.Decode(&s); err != nil {
			break
		}
		entries = append(entries, s)
	}
	return entries
}

var (
	// secretAssignment matches key/value pairs whose key names a credential in
	// URLs (?token=abc), JSON ("api_key":"abc") and CLI-style (password=abc).
	// The optional quotes around the separator are captured so the output keeps
	// valid JSON quoting while only the value is replaced.
	secretAssignment = regexp.MustCompile(`(?i)\b(token|secret|password|api[_-]?key|access[_-]?key)\b("?\s*[=:]\s*"?)([^"&\s,;}]+)`)
	// bearerToken matches a "Bearer <token>" credential, with or without a key.
	bearerToken = regexp.MustCompile(`(?i)\bbearer(?:\s+|[=:]\s*)[A-Za-z0-9._~+/=-]+`)
)

// RedactSecretValues removes credential-looking values from a string before it
// is written to the session history. The key is preserved so the entry stays
// diagnosable; only the value is replaced.
func RedactSecretValues(data string) string {
	if strings.TrimSpace(data) == "" {
		return data
	}
	redacted := bearerToken.ReplaceAllString(data, "Bearer [REDACTED]")
	return secretAssignment.ReplaceAllString(redacted, "${1}${2}[REDACTED]")
}
