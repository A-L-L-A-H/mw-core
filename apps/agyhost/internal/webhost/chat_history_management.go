package webhost

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// chatSessionMgr manages read/write of chat session history via JSONL.
type chatSessionMgr struct {
	mu       sync.Mutex
	sessions []Session // in-memory cache; loaded from JSONL on Start()
}

// DefaultChatSessionMgr is the global session store.
var DefaultChatSessionMgr = &chatSessionMgr{}

// Start initializes the chat session manager by loading existing sessions from
// the JSONL history file. Must be called before the webhost serves traffic.
func (m *chatSessionMgr) Start(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Pick up any history written by the legacy spaced data directory before
	// loading, so an upgrade never hides the user's existing sessions.
	migrateLegacyHistory()

	m.sessions = LoadSessions()
	fmt.Printf("[webhost] Loaded %d chat sessions from JSONL\n", len(m.sessions))
	return nil
}

// Stop persists any in-memory changes to the JSONL history file. AddSession
// writes immediately, so this only exists for symmetry with Start.
func (m *chatSessionMgr) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return rewriteHistoryFile(m.sessions)
}

// Sessions returns a read-only snapshot of the current chat sessions.
func (m *chatSessionMgr) Sessions() []Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Session, len(m.sessions))
	copy(out, m.sessions)
	return out
}

// AddSession upserts a chat session and persists it immediately. Reusing the
// page's conversation ID updates one entry per conversation instead of adding
// an entry per message; a new ID appends and trims to maxChatSessions.
func (m *chatSessionMgr) AddSession(conf Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now().Format(time.RFC3339)
	if conf.CreatedAt == "" {
		conf.CreatedAt = now
	}
	conf.LastAccessed = now
	// Redact before the value reaches either the in-memory snapshot the API
	// serves or the JSONL file.
	conf.Model = RedactSecretValues(conf.Model)
	conf.URL = RedactSecretValues(conf.URL)

	replaced := false
	for i := range m.sessions {
		if m.sessions[i].ConversationID == conf.ConversationID {
			m.sessions[i] = conf
			replaced = true
			break
		}
	}
	if !replaced {
		m.sessions = append(m.sessions, conf)
	}
	if len(m.sessions) > maxChatSessions {
		m.sessions = m.sessions[len(m.sessions)-maxChatSessions:]
	}
	return rewriteHistoryFile(m.sessions)
}

// RemoveSession removes a session by conversation ID.
func (m *chatSessionMgr) RemoveSession(conversationID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	filtered := make([]Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		if s.ConversationID != conversationID {
			filtered = append(filtered, s)
		}
	}
	m.sessions = filtered

	if err := rewriteHistoryFile(m.sessions); err != nil {
		// The in-memory state is already correct; report the persistence
		// failure to the caller instead of pretending the delete succeeded.
		return fmt.Errorf("persist chat history: %w", err)
	}
	return nil
}

// rewriteHistoryFile rewrites the JSONL history file from a slice of sessions,
// redacting credential-looking values on the way out.
func rewriteHistoryFile(sessions []Session) error {
	fpath := chatHistoryFile()
	if fpath == "" {
		return fmt.Errorf("create chat history dir: %w", errNoChatHistoryDir)
	}
	if err := os.MkdirAll(filepath.Dir(fpath), 0o700); err != nil {
		return fmt.Errorf("create chat history dir: %w", err)
	}

	f, err := os.Create(fpath)
	if err != nil {
		return fmt.Errorf("create chat history file: %w", err)
	}
	defer f.Close()

	w := bufio.NewWriter(f)
	for _, s := range sessions {
		s.Model = RedactSecretValues(s.Model)
		s.URL = RedactSecretValues(s.URL)
		b, err := json.Marshal(s)
		if err != nil {
			return fmt.Errorf("encode chat session: %w", err)
		}
		if _, err := w.Write(b); err != nil {
			return fmt.Errorf("write chat session: %w", err)
		}
		if err := w.WriteByte('\n'); err != nil {
			return fmt.Errorf("write chat session terminator: %w", err)
		}
	}
	return w.Flush()
}
