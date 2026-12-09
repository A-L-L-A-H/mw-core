package update

import (
	"crypto/ed25519"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/A-L-L-A-H/mw-agyhost/internal/security"
)

func TestRollbackManagerPrepareBackup(t *testing.T) {
	tmpDir := t.TempDir()
	artifactPath := filepath.Join(tmpDir, "test-binary")
	if err := os.WriteFile(artifactPath, []byte("test binary content"), 0o755); err != nil {
		t.Fatal(err)
	}

	manager := NewRollbackManager(RollbackConfig{
		BackupDir:       filepath.Join(tmpDir, "backups"),
		MaxBackupCount:  3,
		RequireApproval: true,
		AllowMutation:   true,
	})

	err := manager.PrepareBackup(artifactPath, "1.0.0")
	if err != nil {
		t.Fatalf("PrepareBackup failed: %v", err)
	}

	if manager.GetState() != RollbackStatePrepared {
		t.Fatalf("expected state prepared, got %s", manager.GetState())
	}

	backupInfo := manager.GetBackupInfo()
	if backupInfo == nil {
		t.Fatal("expected backup info")
	}
	if backupInfo.Version != "1.0.0" {
		t.Fatalf("expected version 1.0.0, got %s", backupInfo.Version)
	}
	if backupInfo.OriginalPath != artifactPath {
		t.Fatalf("expected original path %s, got %s", artifactPath, backupInfo.OriginalPath)
	}

	// Verify backup file exists
	if _, err := os.Stat(backupInfo.BackupPath); err != nil {
		t.Fatalf("backup file not found: %v", err)
	}

	// Verify metadata file exists
	if _, err := os.Stat(backupInfo.MetadataPath); err != nil {
		t.Fatalf("metadata file not found: %v", err)
	}

	// Verify evidence log
	evidence := manager.GetEvidenceLog()
	if len(evidence) != 1 {
		t.Fatalf("expected 1 evidence entry, got %d", len(evidence))
	}
	if evidence[0].Operation != "backup" {
		t.Fatalf("expected backup operation, got %s", evidence[0].Operation)
	}
}

func TestRollbackManagerRollbackSuccess(t *testing.T) {
	tmpDir := t.TempDir()
	artifactPath := filepath.Join(tmpDir, "test-binary")
	originalContent := []byte("original binary content")
	if err := os.WriteFile(artifactPath, originalContent, 0o755); err != nil {
		t.Fatal(err)
	}

	manager := NewRollbackManager(RollbackConfig{
		BackupDir:       filepath.Join(tmpDir, "backups"),
		MaxBackupCount:  3,
		RequireApproval: false,
		AllowMutation:   true,
	})

	if err := manager.PrepareBackup(artifactPath, "1.0.0"); err != nil {
		t.Fatalf("PrepareBackup failed: %v", err)
	}

	// Modify the artifact to simulate failed update
	updatedContent := []byte("updated binary content")
	if err := os.WriteFile(artifactPath, updatedContent, 0o755); err != nil {
		t.Fatal(err)
	}

	// Perform rollback
	if err := manager.Rollback(nil); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}

	if manager.GetState() != RollbackStateCompleted {
		t.Fatalf("expected state completed, got %s", manager.GetState())
	}

	// Verify artifact was restored
	restoredContent, err := os.ReadFile(artifactPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(restoredContent) != string(originalContent) {
		t.Fatalf("artifact not restored correctly: got %s, want %s", string(restoredContent), string(originalContent))
	}

	// Verify evidence log
	evidence := manager.GetEvidenceLog()
	if len(evidence) != 2 {
		t.Fatalf("expected 2 evidence entries, got %d", len(evidence))
	}
	if evidence[1].Operation != "rollback" || evidence[1].State != "completed" {
		t.Fatalf("expected completed rollback evidence, got %+v", evidence[1])
	}
}

func TestRollbackManagerRollbackRequiresApproval(t *testing.T) {
	tmpDir := t.TempDir()
	artifactPath := filepath.Join(tmpDir, "test-binary")
	if err := os.WriteFile(artifactPath, []byte("test content"), 0o755); err != nil {
		t.Fatal(err)
	}

	manager := NewRollbackManager(RollbackConfig{
		BackupDir:       filepath.Join(tmpDir, "backups"),
		MaxBackupCount:  3,
		RequireApproval: true,
		AllowMutation:   true,
	})

	if err := manager.PrepareBackup(artifactPath, "1.0.0"); err != nil {
		t.Fatalf("PrepareBackup failed: %v", err)
	}

	// Try rollback without approval
	err := manager.Rollback(nil)
	if err == nil {
		t.Fatal("expected approval required error")
	}
	if err != ErrRollbackApprovalRequired {
		t.Fatalf("expected ErrRollbackApprovalRequired, got %v", err)
	}
}

func TestRollbackManagerRollbackMutationDenied(t *testing.T) {
	tmpDir := t.TempDir()
	artifactPath := filepath.Join(tmpDir, "test-binary")
	if err := os.WriteFile(artifactPath, []byte("test content"), 0o755); err != nil {
		t.Fatal(err)
	}

	manager := NewRollbackManager(RollbackConfig{
		BackupDir:       filepath.Join(tmpDir, "backups"),
		MaxBackupCount:  3,
		RequireApproval: false,
		AllowMutation:   false,
	})

	if err := manager.PrepareBackup(artifactPath, "1.0.0"); err != nil {
		t.Fatalf("PrepareBackup failed: %v", err)
	}

	err := manager.Rollback(nil)
	if err == nil {
		t.Fatal("expected mutation denied error")
	}
	if err != ErrRollbackMutationDenied {
		t.Fatalf("expected ErrRollbackMutationDenied, got %v", err)
	}
}

func TestRollbackManagerRollbackWithValidApproval(t *testing.T) {
	tmpDir := t.TempDir()
	artifactPath := filepath.Join(tmpDir, "test-binary")
	originalContent := []byte("original binary content")
	if err := os.WriteFile(artifactPath, originalContent, 0o755); err != nil {
		t.Fatal(err)
	}

	// Generate approval key pair
	pub, priv, err := security.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}

	manager := NewRollbackManager(RollbackConfig{
		BackupDir:       filepath.Join(tmpDir, "backups"),
		MaxBackupCount:  3,
		RequireApproval: true,
		AllowMutation:   true,
		ApprovalKeys:    []string{base64.RawURLEncoding.EncodeToString(pub)},
	})

	if err := manager.PrepareBackup(artifactPath, "1.0.0"); err != nil {
		t.Fatalf("PrepareBackup failed: %v", err)
	}

	// Modify artifact
	if err := os.WriteFile(artifactPath, []byte("updated content"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Create approval evidence
	approval := &security.ApprovalEvidence{
		PlanHash:   "test-plan-hash",
		ApprovedBy: "operator",
		ApprovedAt: time.Now().UTC().Format(time.RFC3339Nano),
		PublicKey:  base64.RawURLEncoding.EncodeToString(pub),
	}

	// Sign the approval message (plan hash + rollback context)
	msg := []byte(approval.PlanHash + "|rollback|" + artifactPath + "|1.0.0")
	sig := ed25519.Sign(priv, msg)
	approval.Signature = base64.RawURLEncoding.EncodeToString(sig)

	// Perform rollback with approval
	if err := manager.Rollback(approval); err != nil {
		t.Fatalf("Rollback with approval failed: %v", err)
	}

	if manager.GetState() != RollbackStateCompleted {
		t.Fatalf("expected state completed, got %s", manager.GetState())
	}

	// Verify restored
	restoredContent, err := os.ReadFile(artifactPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(restoredContent) != string(originalContent) {
		t.Fatalf("artifact not restored correctly")
	}
}

func TestRollbackManagerRollbackRejectsInvalidApproval(t *testing.T) {
	tmpDir := t.TempDir()
	artifactPath := filepath.Join(tmpDir, "test-binary")
	if err := os.WriteFile(artifactPath, []byte("test content"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Generate a different key pair for invalid approval
	_, priv, err := security.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}

	manager := NewRollbackManager(RollbackConfig{
		BackupDir:       filepath.Join(tmpDir, "backups"),
		MaxBackupCount:  3,
		RequireApproval: true,
		AllowMutation:   true,
		ApprovalKeys:    []string{base64.RawURLEncoding.EncodeToString(security.PinnedEd25519PublicKey)},
	})

	if err := manager.PrepareBackup(artifactPath, "1.0.0"); err != nil {
		t.Fatalf("PrepareBackup failed: %v", err)
	}

	// Create approval with wrong key
	approval := &security.ApprovalEvidence{
		PlanHash:   "test-plan-hash",
		ApprovedBy: "operator",
		ApprovedAt: time.Now().UTC().Format(time.RFC3339Nano),
		PublicKey:  base64.RawURLEncoding.EncodeToString(priv.Public().(ed25519.PublicKey)),
	}

	msg := []byte(approval.PlanHash + "|rollback|" + artifactPath + "|1.0.0")
	sig := ed25519.Sign(priv, msg)
	approval.Signature = base64.RawURLEncoding.EncodeToString(sig)

	err = manager.Rollback(approval)
	if err == nil {
		t.Fatal("expected invalid approval error")
	}
	if err != ErrRollbackInvalidEvidence {
		t.Fatalf("expected ErrRollbackInvalidEvidence, got %v", err)
	}
}

func TestRollbackManagerVerifyOnRestore(t *testing.T) {
	tmpDir := t.TempDir()
	artifactPath := filepath.Join(tmpDir, "test-binary")
	originalContent := []byte("original binary content")
	if err := os.WriteFile(artifactPath, originalContent, 0o755); err != nil {
		t.Fatal(err)
	}

	manager := NewRollbackManager(RollbackConfig{
		BackupDir:       filepath.Join(tmpDir, "backups"),
		MaxBackupCount:  3,
		RequireApproval: false,
		AllowMutation:   true,
		VerifyOnRestore: true,
	})

	if err := manager.PrepareBackup(artifactPath, "1.0.0"); err != nil {
		t.Fatalf("PrepareBackup failed: %v", err)
	}

	// Modify artifact
	if err := os.WriteFile(artifactPath, []byte("updated content"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Rollback with verification
	if err := manager.Rollback(nil); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}

	// Verify restored
	restoredContent, err := os.ReadFile(artifactPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(restoredContent) != string(originalContent) {
		t.Fatalf("artifact not restored correctly")
	}
}

func TestRollbackManagerClear(t *testing.T) {
	tmpDir := t.TempDir()
	artifactPath := filepath.Join(tmpDir, "test-binary")
	if err := os.WriteFile(artifactPath, []byte("test content"), 0o755); err != nil {
		t.Fatal(err)
	}

	manager := NewRollbackManager(RollbackConfig{
		BackupDir:       filepath.Join(tmpDir, "backups"),
		MaxBackupCount:  3,
		RequireApproval: false,
		AllowMutation:   true,
	})

	if err := manager.PrepareBackup(artifactPath, "1.0.0"); err != nil {
		t.Fatalf("PrepareBackup failed: %v", err)
	}

	manager.Clear()

	if manager.GetState() != RollbackStateIdle {
		t.Fatalf("expected state idle after clear, got %s", manager.GetState())
	}
	if manager.GetBackupInfo() != nil {
		t.Fatal("expected nil backup info after clear")
	}
}

func TestRollbackManagerEvidenceLogPersistence(t *testing.T) {
	tmpDir := t.TempDir()
	artifactPath := filepath.Join(tmpDir, "test-binary")
	if err := os.WriteFile(artifactPath, []byte("test content"), 0o755); err != nil {
		t.Fatal(err)
	}

	manager := NewRollbackManager(RollbackConfig{
		BackupDir:       filepath.Join(tmpDir, "backups"),
		MaxBackupCount:  3,
		RequireApproval: false,
		AllowMutation:   true,
	})

	if err := manager.PrepareBackup(artifactPath, "1.0.0"); err != nil {
		t.Fatalf("PrepareBackup failed: %v", err)
	}

	evidencePath := filepath.Join(tmpDir, "evidence.json")
	if err := manager.SaveEvidenceLog(evidencePath); err != nil {
		t.Fatalf("SaveEvidenceLog failed: %v", err)
	}

	// Create new manager and load evidence
	manager2 := NewRollbackManager(RollbackConfig{
		BackupDir:       filepath.Join(tmpDir, "backups"),
		MaxBackupCount:  3,
		RequireApproval: false,
		AllowMutation:   true,
	})

	if err := manager2.LoadEvidenceLog(evidencePath); err != nil {
		t.Fatalf("LoadEvidenceLog failed: %v", err)
	}

	evidence := manager2.GetEvidenceLog()
	if len(evidence) != 1 {
		t.Fatalf("expected 1 evidence entry, got %d", len(evidence))
	}
	if evidence[0].Operation != "backup" {
		t.Fatalf("expected backup operation, got %s", evidence[0].Operation)
	}
}

func TestRollbackManagerPruneOldBackups(t *testing.T) {
	tmpDir := t.TempDir()
	artifactPath := filepath.Join(tmpDir, "test-binary")
	if err := os.WriteFile(artifactPath, []byte("test content"), 0o755); err != nil {
		t.Fatal(err)
	}

	manager := NewRollbackManager(RollbackConfig{
		BackupDir:       filepath.Join(tmpDir, "backups"),
		MaxBackupCount:  2,
		MaxRollbackAge:  1 * time.Hour,
		RequireApproval: false,
		AllowMutation:   true,
	})

	// Create multiple backups
	for i := 0; i < 4; i++ {
		manager.Clear()
		version := "1.0.0"
		if err := manager.PrepareBackup(artifactPath, version); err != nil {
			t.Fatalf("PrepareBackup %d failed: %v", i, err)
		}
		time.Sleep(10 * time.Millisecond) // Ensure different timestamps
	}

	// Should only have 2 backups (MaxBackupCount)
	entries, err := os.ReadDir(manager.config.BackupDir)
	if err != nil {
		t.Fatal(err)
	}

	backupCount := 0
	metaCount := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		// filepath.Ext only reports the final extension, so the metadata
		// sidecar "<backup>.meta.json" has ext ".json", not ".meta.json".
		// Match the full suffix instead.
		if strings.HasSuffix(entry.Name(), ".meta.json") {
			metaCount++
			continue
		}
		backupCount++
	}

	// We expect at most 2 backup files (plus metadata files)
	if backupCount > 2 {
		t.Fatalf("expected at most 2 backup files, found %d", backupCount)
	}
	if metaCount > 2 {
		t.Fatalf("expected at most 2 metadata files, found %d", metaCount)
	}
}

func TestRollbackManagerRejectsSymlink(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping symlink test in short mode")
	}
	tmpDir := t.TempDir()
	artifactPath := filepath.Join(tmpDir, "test-binary")
	if err := os.WriteFile(artifactPath, []byte("test content"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Create a symlink (may fail on Windows without privileges)
	symlinkPath := filepath.Join(tmpDir, "symlink-binary")
	if err := os.Symlink(artifactPath, symlinkPath); err != nil {
		t.Skipf("symlink creation failed (may need admin on Windows): %v", err)
	}

	manager := NewRollbackManager(RollbackConfig{
		BackupDir:       filepath.Join(tmpDir, "backups"),
		MaxBackupCount:  3,
		RequireApproval: false,
		AllowMutation:   true,
	})

	err := manager.PrepareBackup(symlinkPath, "1.0.0")
	if err == nil {
		t.Fatal("expected symlink blocked error")
	}
	if err != ErrRollbackSymlinkBlocked {
		t.Fatalf("expected ErrRollbackSymlinkBlocked, got %v", err)
	}
}

func TestRollbackManagerRejectsNonRegularFile(t *testing.T) {
	tmpDir := t.TempDir()
	dirPath := filepath.Join(tmpDir, "not-a-file")
	if err := os.Mkdir(dirPath, 0o755); err != nil {
		t.Fatal(err)
	}

	manager := NewRollbackManager(RollbackConfig{
		BackupDir:       filepath.Join(tmpDir, "backups"),
		MaxBackupCount:  3,
		RequireApproval: false,
		AllowMutation:   true,
	})

	err := manager.PrepareBackup(dirPath, "1.0.0")
	if err == nil {
		t.Fatal("expected not regular file error")
	}
	if err != ErrRollbackArtifactMismatch {
		t.Fatalf("expected ErrRollbackArtifactMismatch, got %v", err)
	}
}

func FuzzRollbackManagerPrepareBackup(f *testing.F) {
	tmpDir := f.TempDir()
	artifactPath := filepath.Join(tmpDir, "test-binary")
	if err := os.WriteFile(artifactPath, []byte("test binary content"), 0o755); err != nil {
		f.Fatal(err)
	}

	manager := NewRollbackManager(RollbackConfig{
		BackupDir:       filepath.Join(tmpDir, "backups"),
		MaxBackupCount:  3,
		RequireApproval: false,
		AllowMutation:   true,
	})

	versions := []string{"1.0.0", "2.0.0", "1.2.3", "0.0.1", "10.20.30"}
	f.Add(versions[0])

	f.Fuzz(func(t *testing.T, version string) {
		manager.Clear()
		_ = manager.PrepareBackup(artifactPath, version)
	})
}
