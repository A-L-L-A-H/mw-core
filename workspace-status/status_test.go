package workspacestatus

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// fixture builds a temp layout:
//
//	base/ecosystem/A-L-L-A-H   <- workspaceRoot
//	base/                       <- repositoryRoot (workspaceRoot/../..)
type fixture struct {
	base          string
	repositoryRoot string
	workspaceRoot string
	manifestPath  string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	base := t.TempDir()
	f := &fixture{
		base:           base,
		repositoryRoot: base,
		workspaceRoot:  filepath.Join(base, "ecosystem", "A-L-L-A-H"),
		manifestPath:   filepath.Join(base, "workspace.json"),
	}
	if err := os.MkdirAll(f.workspaceRoot, 0o755); err != nil {
		t.Fatalf("mkdir workspace root: %v", err)
	}
	return f
}

func (f *fixture) writeManifest(t *testing.T, repos []ManifestRepo) {
	t.Helper()
	manifest := Manifest{
		SchemaVersion: "1.1.0",
		Workspace:     "test",
		Organization:  "org",
		Repositories:  repos,
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	if err := os.WriteFile(f.manifestPath, data, 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
}

// initRepo creates a committed repository with an origin remote.
func initRepo(t *testing.T, path, remoteURL string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	r, err := git.PlainInit(path, false)
	if err != nil {
		t.Fatalf("init repo: %v", err)
	}
	wt, err := r.Worktree()
	if err != nil {
		t.Fatalf("worktree: %v", err)
	}
	if err := os.WriteFile(filepath.Join(path, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatalf("write readme: %v", err)
	}
	if err := wt.AddWithOptions(&git.AddOptions{All: true}); err != nil {
		t.Fatalf("add: %v", err)
	}
	if _, err := wt.Commit("initial", &git.CommitOptions{Author: &object.Signature{
		Name: "Test", Email: "test@test.com", When: time.Now(),
	}}); err != nil {
		t.Fatalf("commit: %v", err)
	}
	head, err := r.Head()
	if err == nil {
		mainRef := plumbing.NewHashReference(plumbing.ReferenceName("refs/heads/main"), head.Hash())
		_ = r.Storer.SetReference(mainRef)
		_ = wt.Checkout(&git.CheckoutOptions{Branch: plumbing.ReferenceName("refs/heads/main")})
	}
	if remoteURL != "" {
		if _, err := r.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{remoteURL}}); err != nil {
			t.Fatalf("remote: %v", err)
		}
	}
}

func (f *fixture) status(t *testing.T) WorkspaceStatus {
	t.Helper()
	st, err := GetWorkspaceStatus(context.Background(), f.manifestPath, f.workspaceRoot)
	if err != nil {
		t.Fatalf("GetWorkspaceStatus: %v", err)
	}
	return st
}

func TestCleanRepo(t *testing.T) {
	f := newFixture(t)
	initRepo(t, filepath.Join(f.workspaceRoot, "test-repo"), "https://github.com/org/test-repo.git")
	f.writeManifest(t, []ManifestRepo{{
		Name: "test-repo", GitHub: "org/test-repo", DefaultBranch: "main", Profile: "test",
	}})

	st := f.status(t)
	if len(st.Repositories) != 1 {
		t.Fatalf("expected 1 repo, got %d", len(st.Repositories))
	}
	rs := st.Repositories[0]
	if rs.Status != StatusClean {
		t.Errorf("status = %s, want clean (branch=%s head=%s path=%s)", rs.Status, rs.Branch, rs.Head, rs.Path)
	}
	if rs.DirtyCount != 0 {
		t.Errorf("dirtyCount = %d, want 0", rs.DirtyCount)
	}
	if rs.Branch != "main" {
		t.Errorf("branch = %q, want main", rs.Branch)
	}
	if len(rs.Head) != 7 {
		t.Errorf("head = %q, want 7 chars", rs.Head)
	}
	if !rs.RemoteMatch || !rs.BranchMatch {
		t.Errorf("expected remote+branch match, got %+v", rs)
	}
	if st.SchemaVersion != "1.0" {
		t.Errorf("schemaVersion = %q, want 1.0", st.SchemaVersion)
	}
	if st.Summary.Total != 1 || st.Summary.Clean != 1 {
		t.Errorf("summary = %+v", st.Summary)
	}
	if st.GeneratedAt == "" {
		t.Error("generatedAt should be set")
	}
}

func TestDirtyStagedUnstagedUntracked(t *testing.T) {
	f := newFixture(t)
	repoPath := filepath.Join(f.workspaceRoot, "test-repo")
	initRepo(t, repoPath, "https://github.com/org/test-repo.git")

	// ignored file must not count - commit .gitignore first so it is not untracked
	r, _ := git.PlainOpen(repoPath)
	wt, _ := r.Worktree()
	if err := os.WriteFile(filepath.Join(repoPath, ".gitignore"), []byte("ignored.txt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := wt.Add(".gitignore"); err != nil {
		t.Fatal(err)
	}
	if _, err := wt.Commit("add gitignore", &git.CommitOptions{Author: &object.Signature{
		Name: "Test", Email: "test@test.com", When: time.Now(),
	}}); err != nil {
		t.Fatal(err)
	}

	// unstaged modification
	if err := os.WriteFile(filepath.Join(repoPath, "README.md"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// untracked file
	if err := os.WriteFile(filepath.Join(repoPath, "new.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// ignored file
	if err := os.WriteFile(filepath.Join(repoPath, "ignored.txt"), []byte("ignored\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	f.writeManifest(t, []ManifestRepo{{
		Name: "test-repo", GitHub: "org/test-repo", DefaultBranch: "main", Profile: "test",
	}})

	rs := f.status(t).Repositories[0]
	if rs.Status != StatusDirty {
		t.Errorf("status = %s, want dirty", rs.Status)
	}
	if rs.DirtyCount != 2 {
		t.Errorf("dirtyCount = %d, want 2 (modified + untracked, ignored excluded)", rs.DirtyCount)
	}
}

func TestStagedChangeCounts(t *testing.T) {
	f := newFixture(t)
	repoPath := filepath.Join(f.workspaceRoot, "test-repo")
	initRepo(t, repoPath, "https://github.com/org/test-repo.git")

	r, err := git.PlainOpen(repoPath)
	if err != nil {
		t.Fatal(err)
	}
	wt, _ := r.Worktree()
	if err := os.WriteFile(filepath.Join(repoPath, "staged.txt"), []byte("staged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := wt.Add("staged.txt"); err != nil {
		t.Fatal(err)
	}

	f.writeManifest(t, []ManifestRepo{{
		Name: "test-repo", GitHub: "org/test-repo", DefaultBranch: "main", Profile: "test",
	}})

	rs := f.status(t).Repositories[0]
	if rs.DirtyCount != 1 {
		t.Errorf("dirtyCount = %d, want 1", rs.DirtyCount)
	}
}

func TestMissingRepo(t *testing.T) {
	f := newFixture(t)
	f.writeManifest(t, []ManifestRepo{{
		Name: "missing-repo", GitHub: "org/missing-repo", DefaultBranch: "main", Profile: "test",
	}})

	st := f.status(t)
	rs := st.Repositories[0]
	if rs.Status != StatusMissing {
		t.Errorf("status = %s, want missing", rs.Status)
	}
	if rs.Branch != "MISSING" {
		t.Errorf("branch = %q, want MISSING", rs.Branch)
	}
	if st.Summary.Missing != 1 {
		t.Errorf("summary missing = %d, want 1", st.Summary.Missing)
	}
}

func TestRemoteMismatch(t *testing.T) {
	f := newFixture(t)
	initRepo(t, filepath.Join(f.workspaceRoot, "test-repo"), "https://github.com/other/other-repo.git")
	f.writeManifest(t, []ManifestRepo{{
		Name: "test-repo", GitHub: "org/test-repo", DefaultBranch: "main", Profile: "test",
	}})

	st := f.status(t)
	rs := st.Repositories[0]
	if rs.Status != StatusMismatch {
		t.Errorf("status = %s, want mismatch", rs.Status)
	}
	if rs.RemoteMatch {
		t.Error("remoteMatch should be false")
	}
	if st.Summary.Mismatch != 1 {
		t.Errorf("summary mismatch = %d, want 1", st.Summary.Mismatch)
	}
}

func TestBranchMismatch(t *testing.T) {
	f := newFixture(t)
	repoPath := filepath.Join(f.workspaceRoot, "test-repo")
	initRepo(t, repoPath, "https://github.com/org/test-repo.git")

	r, _ := git.PlainOpen(repoPath)
	wt, _ := r.Worktree()
	if err := wt.Checkout(&git.CheckoutOptions{Branch: plumbing.ReferenceName("refs/heads/develop"), Create: true}); err != nil {
		t.Fatal(err)
	}

	f.writeManifest(t, []ManifestRepo{{
		Name: "test-repo", GitHub: "org/test-repo", DefaultBranch: "main", Profile: "test",
	}})

	st := f.status(t)
	rs := st.Repositories[0]
	if rs.Status != StatusMismatch {
		t.Errorf("status = %s, want mismatch", rs.Status)
	}
	if rs.BranchMatch {
		t.Error("branchMatch should be false")
	}
	if rs.ManifestBranch != "main" {
		t.Errorf("manifestBranch = %q, want main", rs.ManifestBranch)
	}
}

func TestCustomPathUnderRepositoryRoot(t *testing.T) {
	f := newFixture(t)
	initRepo(t, filepath.Join(f.repositoryRoot, "ecosystem", "A-L-L-A-H", "custom"), "https://github.com/org/test-repo.git")
	f.writeManifest(t, []ManifestRepo{{
		Name: "test-repo", GitHub: "org/test-repo", DefaultBranch: "main", Profile: "test",
		Path: "ecosystem/A-L-L-A-H/custom",
	}})

	rs := f.status(t).Repositories[0]
	if rs.Status != StatusClean {
		t.Errorf("status = %s, want clean (path=%s)", rs.Status, rs.Path)
	}
	if !strings.Contains(rs.Path, filepath.Join("ecosystem", "A-L-L-A-H", "custom")) {
		t.Errorf("path = %q, want custom path under repository root", rs.Path)
	}
}

func TestAbsoluteLookingPathStaysUnderRepositoryRoot(t *testing.T) {
	f := newFixture(t)
	initRepo(t, filepath.Join(f.repositoryRoot, "absolute", "test-repo"), "https://github.com/org/test-repo.git")
	f.writeManifest(t, []ManifestRepo{{
		Name: "test-repo", GitHub: "org/test-repo", DefaultBranch: "main", Profile: "test",
		Path: "/absolute/test-repo",
	}})

	rs := f.status(t).Repositories[0]
	if rs.Status != StatusClean {
		t.Errorf("status = %s, want clean (path=%s)", rs.Status, rs.Path)
	}
	if !strings.HasPrefix(rs.Path, f.repositoryRoot) {
		t.Errorf("path = %q, want prefix %q", rs.Path, f.repositoryRoot)
	}
}

func TestRootFieldIgnored(t *testing.T) {
	f := newFixture(t)
	initRepo(t, filepath.Join(f.workspaceRoot, "test-repo"), "https://github.com/org/test-repo.git")
	f.writeManifest(t, []ManifestRepo{{
		Name: "test-repo", GitHub: "org/test-repo", DefaultBranch: "main", Profile: "test",
		Root: "ecosystem",
	}})

	rs := f.status(t).Repositories[0]
	if rs.Status != StatusClean {
		t.Errorf("status = %s, want clean (root must be ignored)", rs.Status)
	}
}

func TestGitDirFilePointer(t *testing.T) {
	f := newFixture(t)
	mainRepo := filepath.Join(f.base, "gitdirs", "main")
	initRepo(t, mainRepo, "https://github.com/org/test-repo.git")

	// Simulate a linked worktree: .git file pointing at the main repo's gitdir.
	linked := filepath.Join(f.workspaceRoot, "test-repo")
	if err := os.MkdirAll(linked, 0o755); err != nil {
		t.Fatal(err)
	}
	gitDirPointer := filepath.Join(mainRepo, ".git", "worktrees", "linked")
	if err := os.MkdirAll(gitDirPointer, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDirPointer, "commondir"), []byte("../..\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDirPointer, "gitdir"), []byte(filepath.Join(linked, ".git")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDirPointer, "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(linked, ".git"), []byte("gitdir: "+gitDirPointer+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	f.writeManifest(t, []ManifestRepo{{
		Name: "test-repo", GitHub: "org/test-repo", DefaultBranch: "main", Profile: "test",
	}})

	rs := f.status(t).Repositories[0]
	if rs.Status == StatusMissing {
		t.Errorf("gitdir pointer repo should be inspectable, got missing")
	}
}

func TestOrphanDiscovery(t *testing.T) {
	f := newFixture(t)
	initRepo(t, filepath.Join(f.workspaceRoot, "declared-repo"), "https://github.com/org/declared-repo.git")
	initRepo(t, filepath.Join(f.workspaceRoot, "orphan-b"), "https://github.com/org/orphan-b.git")
	initRepo(t, filepath.Join(f.workspaceRoot, "orphan-a"), "https://github.com/org/orphan-a.git")

	f.writeManifest(t, []ManifestRepo{{
		Name: "declared-repo", GitHub: "org/declared-repo", DefaultBranch: "main", Profile: "test",
	}})

	st := f.status(t)
	if len(st.Repositories) != 3 {
		t.Fatalf("expected 3 rows (1 declared + 2 orphans), got %d", len(st.Repositories))
	}
	if st.Repositories[0].Repo != "declared-repo" {
		t.Errorf("manifest rows must come first, got %q", st.Repositories[0].Repo)
	}
	if st.Repositories[1].Repo != "orphan-a" || st.Repositories[2].Repo != "orphan-b" {
		t.Errorf("orphans must be sorted by repo, got %q, %q", st.Repositories[1].Repo, st.Repositories[2].Repo)
	}
	orphan := st.Repositories[1]
	if orphan.Status != StatusOrphan {
		t.Errorf("status = %s, want orphan", orphan.Status)
	}
	if orphan.ExpectedRemote != "-" || orphan.ManifestBranch != "-" {
		t.Errorf("orphan expected placeholders, got %+v", orphan)
	}
	if orphan.RemoteMatch || orphan.BranchMatch {
		t.Errorf("orphan matches must be false, got %+v", orphan)
	}
	if st.Summary.Orphan != 2 || st.Summary.Total != 3 {
		t.Errorf("summary = %+v", st.Summary)
	}
}

func TestUnbornRepo(t *testing.T) {
	f := newFixture(t)
	repoPath := filepath.Join(f.workspaceRoot, "test-repo")
	if err := os.MkdirAll(repoPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := git.PlainInit(repoPath, false); err != nil {
		t.Fatal(err)
	}

	f.writeManifest(t, []ManifestRepo{{
		Name: "test-repo", GitHub: "org/test-repo", DefaultBranch: "main", Profile: "test",
	}})

	rs := f.status(t).Repositories[0]
	if rs.Branch != "UNBORN" {
		t.Errorf("branch = %q, want UNBORN", rs.Branch)
	}
	if rs.Head != "unborn" {
		t.Errorf("head = %q, want unborn", rs.Head)
	}
	if rs.Status != StatusMismatch {
		t.Errorf("status = %s, want mismatch", rs.Status)
	}
}

func TestCustomPathWindowsBackslashAndVolume(t *testing.T) {
	f := newFixture(t)
	initRepo(t, filepath.Join(f.repositoryRoot, "custom", "win-repo"), "https://github.com/org/test-repo.git")
	f.writeManifest(t, []ManifestRepo{{
		Name: "test-repo", GitHub: "org/test-repo", DefaultBranch: "main", Profile: "test",
		Path: `Z:\custom\win-repo`,
	}})

	rs := f.status(t).Repositories[0]
	if rs.Status != StatusClean {
		t.Errorf("status = %s, want clean (path=%s)", rs.Status, rs.Path)
	}
	if !strings.HasPrefix(rs.Path, f.repositoryRoot) {
		t.Errorf("path = %q, want prefix %q", rs.Path, f.repositoryRoot)
	}
}

func TestDetachedHead(t *testing.T) {
	f := newFixture(t)
	repoPath := filepath.Join(f.workspaceRoot, "test-repo")
	initRepo(t, repoPath, "https://github.com/org/test-repo.git")

	r, _ := git.PlainOpen(repoPath)
	wt, _ := r.Worktree()
	head, err := r.Head()
	if err != nil {
		t.Fatal(err)
	}
	if err := wt.Checkout(&git.CheckoutOptions{Hash: head.Hash()}); err != nil {
		t.Fatal(err)
	}

	f.writeManifest(t, []ManifestRepo{{
		Name: "test-repo", GitHub: "org/test-repo", DefaultBranch: "main", Profile: "test",
	}})

	rs := f.status(t).Repositories[0]
	if rs.Branch != "HEAD" {
		t.Errorf("branch = %q, want HEAD", rs.Branch)
	}
}

func TestContextCancellation(t *testing.T) {
	f := newFixture(t)
	initRepo(t, filepath.Join(f.workspaceRoot, "test-repo"), "https://github.com/org/test-repo.git")
	f.writeManifest(t, []ManifestRepo{{
		Name: "test-repo", GitHub: "org/test-repo", DefaultBranch: "main", Profile: "test",
	}})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	st, err := GetWorkspaceStatus(ctx, f.manifestPath, f.workspaceRoot)
	if err == nil {
		t.Fatal("expected context error")
	}
	if st.SchemaVersion != "" {
		t.Error("expected empty envelope on cancellation")
	}
}

func TestInvalidSchemaVersion(t *testing.T) {
	cases := []string{"", "2.0.0", "not-a-version", "1", "1.foo", "1."}
	for _, version := range cases {
		f := newFixture(t)
		data, _ := json.Marshal(Manifest{SchemaVersion: version})
		if err := os.WriteFile(f.manifestPath, data, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := GetWorkspaceStatus(context.Background(), f.manifestPath, f.workspaceRoot); err == nil {
			t.Errorf("schemaVersion %q: expected error", version)
		}
	}
}

func TestSupportedSchemaVersions(t *testing.T) {
	for _, version := range []string{"1.0.0", "1.1.0", "1.2"} {
		f := newFixture(t)
		data, _ := json.Marshal(Manifest{SchemaVersion: version, Repositories: []ManifestRepo{}})
		if err := os.WriteFile(f.manifestPath, data, 0o644); err != nil {
			t.Fatal(err)
		}
		st, err := GetWorkspaceStatus(context.Background(), f.manifestPath, f.workspaceRoot)
		if err != nil {
			t.Errorf("schemaVersion %q: unexpected error %v", version, err)
			continue
		}
		if st.Repositories == nil {
			t.Errorf("schemaVersion %q: repositories must be non-nil", version)
		}
	}
}

func TestNormalizeRemote(t *testing.T) {
	cases := map[string]string{
		"https://github.com/org/repo.git":         "https://github.com/org/repo",
		"https://user:pass@github.com/org/repo.git": "https://github.com/org/repo",
		"git@github.com:org/repo.git":             "https://github.com/org/repo",
		"ssh://git@github.com/org/repo.git":        "https://github.com/org/repo",
		"https://github.com/org/repo/":            "https://github.com/org/repo",
		"HTTPS://GITHUB.COM/Org/Repo.git":         "https://github.com/org/repo",
		"-":                                       "",
		"":                                        "",
	}
	for in, want := range cases {
		if got := normalizeRemote(in); got != want {
			t.Errorf("normalizeRemote(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRedactRemoteURL(t *testing.T) {
	cases := map[string]string{
		"https://github.com/org/repo.git":            "https://github.com/org/repo.git",
		"https://user:pass@github.com/org/repo.git":  "https://github.com/org/repo.git",
		"https://token@github.com/org/repo.git":      "https://github.com/org/repo.git",
		"http://user:secret@example.com/repo.git":    "http://example.com/repo.git",
		"git@github.com:org/repo.git":                "git@github.com:org/repo.git",
		"ssh://git@github.com/org/repo.git":           "ssh://git@github.com/org/repo.git",
		"ssh://git:secret@github.com/org/repo.git":   "ssh://git@github.com/org/repo.git",
		"-":                                         "-",
		"":                                          "-",
	}
	for in, want := range cases {
		got := redactRemoteURL(in)
		if got != want {
			t.Errorf("redactRemoteURL(%q) = %q, want %q", in, got, want)
		}
		if strings.Contains(got, "pass") || strings.Contains(got, "secret") {
			t.Errorf("redactRemoteURL(%q) leaked credentials: %q", in, got)
		}
	}
}

func TestExpectedRemote(t *testing.T) {
	cases := map[string]string{
		"org/repo":    "https://github.com/org/repo.git",
		"":            "-",
		"  org/repo ": "https://github.com/org/repo.git",
	}
	for in, want := range cases {
		if got := expectedRemote(in); got != want {
			t.Errorf("expectedRemote(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestJSONEnvelope(t *testing.T) {
	f := newFixture(t)
	port := 4310
	initRepo(t, filepath.Join(f.workspaceRoot, "test-repo"), "https://github.com/org/test-repo.git")
	f.writeManifest(t, []ManifestRepo{{
		Name: "test-repo", GitHub: "org/test-repo", DefaultBranch: "main", Profile: "test",
		Port: &port,
	}})

	st := f.status(t)
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed["schemaVersion"] != "1.0" {
		t.Errorf("schemaVersion = %v, want 1.0", parsed["schemaVersion"])
	}
	repos, ok := parsed["repositories"].([]any)
	if !ok {
		t.Fatalf("repositories is not an array: %T", parsed["repositories"])
	}
	repo := repos[0].(map[string]any)
	for _, field := range []string{
		"repo", "profile", "status", "branch", "head", "dirtyCount", "remoteUrl",
		"expectedRemote", "remoteMatch", "branchMatch", "manifestBranch", "port", "path",
	} {
		if _, ok := repo[field]; !ok {
			t.Errorf("missing JSON field %q", field)
		}
	}
	if _, ok := parsed["summary"].(map[string]any); !ok {
		t.Error("summary must be an object")
	}
}

func TestEmptyRepositoriesMarshalsAsArray(t *testing.T) {
	f := newFixture(t)
	f.writeManifest(t, []ManifestRepo{})
	st := f.status(t)
	data, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"repositories":[]`) {
		t.Errorf("expected empty array, got %s", string(data))
	}
}
