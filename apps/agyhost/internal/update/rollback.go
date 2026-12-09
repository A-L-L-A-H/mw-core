// Package update provides rollback functionality for production updates.
// It creates exact-path atomic backups and rollback state transitions,
// restoring prior executable and metadata after activation failure while
// retaining audit evidence.
package update

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/A-L-L-A-H/mw-agyhost/internal/security"
)

var (
	ErrRollbackNoBackup         = errors.New("no backup available for rollback")
	ErrRollbackPathMismatch     = errors.New("rollback target path mismatch")
	ErrRollbackMutationDenied   = errors.New("rollback mutation denied by policy")
	ErrRollbackSymlinkBlocked   = errors.New("rollback target is a symlink, junction, or reparse point")
	ErrRollbackArtifactMismatch = errors.New("backup artifact does not match expected identity")
	ErrRollbackStatFailed       = errors.New("rollback artifact cannot be stat'ed")
	ErrRollbackReadFailed       = errors.New("rollback artifact cannot be read")
	ErrRollbackWriteFailed      = errors.New("rollback artifact cannot be written")
	ErrRollbackApprovalRequired = errors.New("rollback requires explicit approval evidence")
	ErrRollbackInvalidEvidence  = errors.New("rollback approval evidence is invalid")
	ErrRollbackNoPreviousState  = errors.New("no previous state to rollback to")
)

// RollbackState represents the state of a rollback operation.
type RollbackState int

const (
	RollbackStateIdle RollbackState = iota
	RollbackStatePrepared
	RollbackStateActive
	RollbackStateCompleted
	RollbackStateFailed
)

func (s RollbackState) String() string {
	switch s {
	case RollbackStateIdle:
		return "idle"
	case RollbackStatePrepared:
		return "prepared"
	case RollbackStateActive:
		return "active"
	case RollbackStateCompleted:
		return "completed"
	case RollbackStateFailed:
		return "failed"
	default:
		return "unknown"
	}
}

// RollbackConfig configures the rollback manager.
type RollbackConfig struct {
	BackupDir       string
	MaxBackupCount  int
	RequireApproval bool
	ApprovalKeys    []string // base64-encoded ed25519 public keys
	AllowMutation   bool
	ReplayStore     *security.ReplayStore
	MaxRollbackAge  time.Duration
	VerifyOnRestore bool
}

// RollbackEvidence represents audit evidence for a rollback operation.
type RollbackEvidence struct {
	Timestamp      time.Time `json:"timestamp"`
	Operation      string    `json:"operation"` // "backup", "rollback", "restore"
	FromVersion    string    `json:"from_version,omitempty"`
	ToVersion      string    `json:"to_version,omitempty"`
	ArtifactPath   string    `json:"artifact_path"`
	BackupPath     string    `json:"backup_path,omitempty"`
	SHA256         string    `json:"sha256"`
	Size           int64     `json:"size"`
	ApprovedBy     string    `json:"approved_by,omitempty"`
	ApprovalSig    string    `json:"approval_signature,omitempty"`
	ApprovalPubKey string    `json:"approval_public_key,omitempty"`
	State          string    `json:"state"`
	Error          string    `json:"error,omitempty"`
}

// RollbackManager manages atomic backup and rollback operations.
type RollbackManager struct {
	mu           sync.RWMutex
	config       RollbackConfig
	currentState RollbackState
	backupInfo   *BackupInfo
	evidenceLog  []RollbackEvidence
}

// BackupInfo contains metadata about a backup.
type BackupInfo struct {
	OriginalPath string    `json:"original_path"`
	BackupPath   string    `json:"backup_path"`
	SHA256       string    `json:"sha256"`
	Size         int64     `json:"size"`
	Version      string    `json:"version"`
	CreatedAt    time.Time `json:"created_at"`
	MetadataPath string    `json:"metadata_path"`
}

// NewRollbackManager creates a new rollback manager.
func NewRollbackManager(config RollbackConfig) *RollbackManager {
	if config.BackupDir == "" {
		config.BackupDir = filepath.Join(os.TempDir(), "agy-host", "rollback")
	}
	if config.MaxBackupCount <= 0 {
		config.MaxBackupCount = 3
	}
	if config.MaxRollbackAge <= 0 {
		config.MaxRollbackAge = 24 * time.Hour
	}

	return &RollbackManager{
		config:       config,
		currentState: RollbackStateIdle,
		evidenceLog:  make([]RollbackEvidence, 0, 10),
	}
}

// PrepareBackup creates an atomic backup of the current executable before an update.
// This must be called before applying any update.
func (m *RollbackManager) PrepareBackup(artifactPath, version string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.currentState != RollbackStateIdle {
		return errors.New("backup already prepared or rollback in progress")
	}

	// Verify artifact exists and is valid
	absPath, err := filepath.Abs(artifactPath)
	if err != nil {
		return ErrRollbackStatFailed
	}

	info, err := os.Lstat(absPath)
	if err != nil {
		return ErrRollbackStatFailed
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return ErrRollbackSymlinkBlocked
	}
	if !info.Mode().IsRegular() {
		return ErrRollbackArtifactMismatch
	}

	// Calculate SHA256
	f, err := os.Open(absPath)
	if err != nil {
		return ErrRollbackReadFailed
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		f.Close()
		return ErrRollbackReadFailed
	}
	f.Close()
	artifactSHA256 := hex.EncodeToString(h.Sum(nil))

	// Create backup directory
	if err := os.MkdirAll(m.config.BackupDir, 0o700); err != nil {
		return ErrRollbackWriteFailed
	}

	// Create backup filename with timestamp
	timestamp := time.Now().UTC().Format("20060102T150405Z")
	backupName := fmt.Sprintf("backup-%s-%s%s", version, timestamp, filepath.Ext(artifactPath))
	backupPath := filepath.Join(m.config.BackupDir, backupName)

	// Copy artifact to backup location (atomic via rename)
	tmpPath := backupPath + ".tmp"
	if err := copyFile(absPath, tmpPath); err != nil {
		return ErrRollbackWriteFailed
	}
	if err := os.Rename(tmpPath, backupPath); err != nil {
		os.Remove(tmpPath)
		return ErrRollbackWriteFailed
	}

	// Create metadata file
	metadata := BackupInfo{
		OriginalPath: absPath,
		BackupPath:   backupPath,
		SHA256:       artifactSHA256,
		Size:         info.Size(),
		Version:      version,
		CreatedAt:    time.Now().UTC(),
		MetadataPath: backupPath + ".meta.json",
	}

	metaBytes, err := json.MarshalIndent(metadata, "", "  ")
	if err != nil {
		os.Remove(backupPath)
		return ErrRollbackWriteFailed
	}
	if err := os.WriteFile(metadata.MetadataPath, metaBytes, 0o600); err != nil {
		os.Remove(backupPath)
		return ErrRollbackWriteFailed
	}

	// Prune old backups
	m.pruneOldBackups()

	// Record evidence
	m.recordEvidence(RollbackEvidence{
		Timestamp:    time.Now().UTC(),
		Operation:    "backup",
		FromVersion:  version,
		ArtifactPath: absPath,
		BackupPath:   backupPath,
		SHA256:       artifactSHA256,
		Size:         info.Size(),
		State:        "prepared",
	})

	m.backupInfo = &metadata
	m.currentState = RollbackStatePrepared

	return nil
}

// Rollback restores the previous backup after an update failure.
// Requires approval evidence if configured.
func (m *RollbackManager) Rollback(approval *security.ApprovalEvidence) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.currentState != RollbackStatePrepared {
		return ErrRollbackNoBackup
	}

	if m.config.RequireApproval {
		if approval == nil {
			return ErrRollbackApprovalRequired
		}
		if err := m.verifyApproval(approval); err != nil {
			m.recordEvidence(RollbackEvidence{
				Timestamp:    time.Now().UTC(),
				Operation:    "rollback",
				FromVersion:  m.backupInfo.Version,
				ArtifactPath: m.backupInfo.OriginalPath,
				BackupPath:   m.backupInfo.BackupPath,
				SHA256:       m.backupInfo.SHA256,
				Size:         m.backupInfo.Size,
				State:        "failed",
				Error:        fmt.Sprintf("approval verification failed: %v", err),
			})
			return ErrRollbackInvalidEvidence
		}
	}

	if !m.config.AllowMutation {
		m.recordEvidence(RollbackEvidence{
			Timestamp:    time.Now().UTC(),
			Operation:    "rollback",
			FromVersion:  m.backupInfo.Version,
			ArtifactPath: m.backupInfo.OriginalPath,
			BackupPath:   m.backupInfo.BackupPath,
			SHA256:       m.backupInfo.SHA256,
			Size:         m.backupInfo.Size,
			State:        "failed",
			Error:        "mutation denied by policy",
		})
		return ErrRollbackMutationDenied
	}

	m.currentState = RollbackStateActive

	// Verify backup integrity
	if m.config.VerifyOnRestore {
		if err := m.verifyBackupIntegrity(); err != nil {
			m.currentState = RollbackStateFailed
			m.recordEvidence(RollbackEvidence{
				Timestamp:    time.Now().UTC(),
				Operation:    "rollback",
				FromVersion:  m.backupInfo.Version,
				ArtifactPath: m.backupInfo.OriginalPath,
				BackupPath:   m.backupInfo.BackupPath,
				SHA256:       m.backupInfo.SHA256,
				Size:         m.backupInfo.Size,
				State:        "failed",
				Error:        fmt.Sprintf("backup integrity check failed: %v", err),
			})
			return fmt.Errorf("backup integrity check failed: %w", err)
		}
	}

	// Restore backup to original location
	tmpRestorePath := m.backupInfo.OriginalPath + ".rollback.tmp"
	if err := copyFile(m.backupInfo.BackupPath, tmpRestorePath); err != nil {
		m.currentState = RollbackStateFailed
		m.recordEvidence(RollbackEvidence{
			Timestamp:    time.Now().UTC(),
			Operation:    "rollback",
			FromVersion:  m.backupInfo.Version,
			ArtifactPath: m.backupInfo.OriginalPath,
			BackupPath:   m.backupInfo.BackupPath,
			SHA256:       m.backupInfo.SHA256,
			Size:         m.backupInfo.Size,
			State:        "failed",
			Error:        fmt.Sprintf("restore copy failed: %v", err),
		})
		return ErrRollbackWriteFailed
	}

	// Atomic rename to restore
	if err := os.Rename(tmpRestorePath, m.backupInfo.OriginalPath); err != nil {
		os.Remove(tmpRestorePath)
		m.currentState = RollbackStateFailed
		m.recordEvidence(RollbackEvidence{
			Timestamp:    time.Now().UTC(),
			Operation:    "rollback",
			FromVersion:  m.backupInfo.Version,
			ArtifactPath: m.backupInfo.OriginalPath,
			BackupPath:   m.backupInfo.BackupPath,
			SHA256:       m.backupInfo.SHA256,
			Size:         m.backupInfo.Size,
			State:        "failed",
			Error:        fmt.Sprintf("restore rename failed: %v", err),
		})
		return ErrRollbackWriteFailed
	}

	// Verify restored artifact
	if m.config.VerifyOnRestore {
		if err := m.verifyRestoredArtifact(); err != nil {
			m.currentState = RollbackStateFailed
			m.recordEvidence(RollbackEvidence{
				Timestamp:    time.Now().UTC(),
				Operation:    "rollback",
				FromVersion:  m.backupInfo.Version,
				ArtifactPath: m.backupInfo.OriginalPath,
				BackupPath:   m.backupInfo.BackupPath,
				SHA256:       m.backupInfo.SHA256,
				Size:         m.backupInfo.Size,
				State:        "failed",
				Error:        fmt.Sprintf("restored artifact verification failed: %v", err),
			})
			return fmt.Errorf("restored artifact verification failed: %w", err)
		}
	}

	m.currentState = RollbackStateCompleted

	m.recordEvidence(RollbackEvidence{
		Timestamp:    time.Now().UTC(),
		Operation:    "rollback",
		FromVersion:  m.backupInfo.Version,
		ArtifactPath: m.backupInfo.OriginalPath,
		BackupPath:   m.backupInfo.BackupPath,
		SHA256:       m.backupInfo.SHA256,
		Size:         m.backupInfo.Size,
		State:        "completed",
	})

	// Clear backup info after successful rollback
	m.backupInfo = nil

	return nil
}

// GetState returns the current rollback state.
func (m *RollbackManager) GetState() RollbackState {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.currentState
}

// GetBackupInfo returns the current backup info (if prepared).
func (m *RollbackManager) GetBackupInfo() *BackupInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.backupInfo == nil {
		return nil
	}
	// Return a copy
	info := *m.backupInfo
	return &info
}

// GetEvidenceLog returns a copy of the audit evidence log.
func (m *RollbackManager) GetEvidenceLog() []RollbackEvidence {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]RollbackEvidence, len(m.evidenceLog))
	copy(result, m.evidenceLog)
	return result
}

// SaveEvidenceLog persists the evidence log to disk.
func (m *RollbackManager) SaveEvidenceLog(path string) error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	data, err := json.MarshalIndent(m.evidenceLog, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// LoadEvidenceLog loads the evidence log from disk.
func (m *RollbackManager) LoadEvidenceLog(path string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			m.evidenceLog = make([]RollbackEvidence, 0)
			return nil
		}
		return err
	}
	return json.Unmarshal(data, &m.evidenceLog)
}

// Clear resets the manager to idle state.
func (m *RollbackManager) Clear() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.currentState = RollbackStateIdle
	m.backupInfo = nil
}

// verifyBackupIntegrity checks that the backup matches the recorded metadata.
func (m *RollbackManager) verifyBackupIntegrity() error {
	info, err := os.Lstat(m.backupInfo.BackupPath)
	if err != nil {
		return ErrRollbackStatFailed
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return ErrRollbackSymlinkBlocked
	}
	if !info.Mode().IsRegular() {
		return ErrRollbackArtifactMismatch
	}
	if info.Size() != m.backupInfo.Size {
		return ErrRollbackArtifactMismatch
	}

	f, err := os.Open(m.backupInfo.BackupPath)
	if err != nil {
		return ErrRollbackReadFailed
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ErrRollbackReadFailed
	}
	actualSHA256 := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(actualSHA256, m.backupInfo.SHA256) {
		return ErrRollbackArtifactMismatch
	}

	return nil
}

// verifyRestoredArtifact checks that the restored artifact matches the backup.
func (m *RollbackManager) verifyRestoredArtifact() error {
	info, err := os.Lstat(m.backupInfo.OriginalPath)
	if err != nil {
		return ErrRollbackStatFailed
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return ErrRollbackSymlinkBlocked
	}
	if !info.Mode().IsRegular() {
		return ErrRollbackArtifactMismatch
	}
	if info.Size() != m.backupInfo.Size {
		return ErrRollbackArtifactMismatch
	}

	f, err := os.Open(m.backupInfo.OriginalPath)
	if err != nil {
		return ErrRollbackReadFailed
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ErrRollbackReadFailed
	}
	actualSHA256 := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(actualSHA256, m.backupInfo.SHA256) {
		return ErrRollbackArtifactMismatch
	}

	return nil
}

// verifyApproval verifies the rollback approval evidence.
func (m *RollbackManager) verifyApproval(approval *security.ApprovalEvidence) error {
	if approval.PlanHash == "" || approval.Signature == "" || approval.PublicKey == "" {
		return errors.New("incomplete approval evidence")
	}

	// Decode public key
	pubKey, err := decodeVerifierPublicKey(approval.PublicKey)
	if err != nil {
		return fmt.Errorf("invalid public key: %w", err)
	}

	// Verify key is in allowed list
	if len(m.config.ApprovalKeys) > 0 {
		matched := false
		for _, allowed := range m.config.ApprovalKeys {
			allowedKey, err := decodeVerifierPublicKey(allowed)
			if err != nil {
				continue
			}
			if bytes.Equal(pubKey, allowedKey) {
				matched = true
				break
			}
		}
		if !matched {
			return errors.New("approval key not authorized")
		}
	}

	// Decode signature
	sig, err := decodeVerifierSignature(approval.Signature)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New("invalid signature")
	}

	// Verify signature over plan hash + rollback context
	msg := []byte(approval.PlanHash + "|rollback|" + m.backupInfo.OriginalPath + "|" + m.backupInfo.Version)
	if !ed25519.Verify(pubKey, msg, sig) {
		return errors.New("invalid signature")
	}

	return nil
}

// pruneOldBackups removes backups exceeding MaxBackupCount or MaxRollbackAge.
//
// Backups are named "backup-<version>-<timestamp><ext>" and each one carries a
// "<backup>.meta.json" sidecar. The previous implementation grouped files by
// their full name, which made every timestamped backup its own group, so
// MaxBackupCount never pruned anything and the backup directory grew without
// bound. Pruning now counts actual backup artifacts (metadata sidecars are
// removed together with the backup they describe) and keeps the newest ones.
func (m *RollbackManager) pruneOldBackups() {
	entries, err := os.ReadDir(m.config.BackupDir)
	if err != nil {
		return
	}

	type backupFile struct {
		path    string
		modTime time.Time
	}

	var backups []backupFile
	var metas []backupFile
	cutoff := time.Now().UTC().Add(-m.config.MaxRollbackAge)

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		path := filepath.Join(m.config.BackupDir, entry.Name())
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			os.Remove(path)
			continue
		}
		if strings.HasSuffix(entry.Name(), ".meta.json") {
			metas = append(metas, backupFile{path: path, modTime: info.ModTime()})
			continue
		}
		backups = append(backups, backupFile{path: path, modTime: info.ModTime()})
	}

	// Sort backups by modification time (newest first).
	for i := 0; i < len(backups)-1; i++ {
		for j := i + 1; j < len(backups); j++ {
			if backups[i].modTime.Before(backups[j].modTime) {
				backups[i], backups[j] = backups[j], backups[i]
			}
		}
	}

	// Remove every backup beyond MaxBackupCount together with its metadata.
	removed := make(map[string]bool)
	for i := m.config.MaxBackupCount; i < len(backups); i++ {
		os.Remove(backups[i].path)
		removed[backups[i].path] = true
		os.Remove(backups[i].path + ".meta.json")
	}

	// Drop orphaned metadata sidecars whose backup artifact is gone.
	for _, meta := range metas {
		base := strings.TrimSuffix(meta.path, ".meta.json")
		if removed[base] {
			os.Remove(meta.path)
		}
	}
}

// recordEvidence adds an audit record.
func (m *RollbackManager) recordEvidence(evidence RollbackEvidence) {
	m.evidenceLog = append(m.evidenceLog, evidence)
	// Keep only last 100 entries
	if len(m.evidenceLog) > 100 {
		m.evidenceLog = m.evidenceLog[len(m.evidenceLog)-100:]
	}
}

// copyFile copies a file from src to dst.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer func() {
		_ = out.Close()
	}()

	_, err = io.Copy(out, in)
	if err != nil {
		return err
	}
	return out.Sync()
}
