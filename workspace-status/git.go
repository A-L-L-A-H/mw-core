package workspacestatus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
)

var semverRegex = regexp.MustCompile(`^1\.\d+(\.\d+)?(-[0-9A-Za-z.-]+)?$`)

func GetWorkspaceStatus(ctx context.Context, manifestPath, workspaceRoot string) (WorkspaceStatus, error) {
	manifestData, err := os.ReadFile(manifestPath)
	if err != nil {
		return WorkspaceStatus{}, fmt.Errorf("read manifest: %w", err)
	}

	var manifest Manifest
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		return WorkspaceStatus{}, fmt.Errorf("parse manifest: %w", err)
	}

	if err := validateManifest(&manifest); err != nil {
		return WorkspaceStatus{}, fmt.Errorf("manifest validation: %w", err)
	}

	absWorkspaceRoot, err := filepath.Abs(filepath.Clean(workspaceRoot))
	if err != nil {
		return WorkspaceStatus{}, fmt.Errorf("resolve workspace root: %w", err)
	}
	workspaceRoot = absWorkspaceRoot
	repositoryRoot := filepath.Clean(filepath.Join(workspaceRoot, "..", ".."))

	var repos = []RepoStatus{}
	declaredPaths := make(map[string]bool)

	for _, r := range manifest.Repositories {
		select {
		case <-ctx.Done():
			return WorkspaceStatus{}, ctx.Err()
		default:
		}

		repoPath := resolveRepoPath(workspaceRoot, repositoryRoot, &r)
		declaredPaths[strings.ToLower(repoPath)] = true

		rs := inspectRepo(ctx, repoPath, &r, manifest.Organization)
		repos = append(repos, rs)
	}

	orphans := discoverOrphans(ctx, workspaceRoot, repositoryRoot, declaredPaths)
	repos = append(repos, orphans...)

	return buildWorkspaceStatus(&manifest, repos), nil
}

func validateManifest(m *Manifest) error {
	if m.SchemaVersion == "" {
		return errors.New("schemaVersion is empty")
	}
	if !semverRegex.MatchString(m.SchemaVersion) {
		return fmt.Errorf("invalid or unsupported schemaVersion: %s (expected 1.x)", m.SchemaVersion)
	}
	for i, r := range m.Repositories {
		if strings.TrimSpace(r.Name) == "" {
			return fmt.Errorf("repositories[%d].name is empty", i)
		}
		if r.Name != filepath.Base(r.Name) || r.Name == "." || r.Name == ".." || strings.ContainsAny(r.Name, `/\\`) {
			return fmt.Errorf("repositories[%d].name is not a single path component: %q", i, r.Name)
		}
		if strings.ContainsRune(r.Name, '\x00') || strings.ContainsRune(r.Name, ':') {
			return fmt.Errorf("repositories[%d].name contains unsafe characters: %q", i, r.Name)
		}
		if r.Path != "" {
			clean := strings.ReplaceAll(strings.TrimSpace(r.Path), `\\`, `/`)
			if strings.ContainsRune(clean, '\x00') {
				return fmt.Errorf("repositories[%d].path is unsafe: %q", i, r.Path)
			}
			for _, part := range strings.Split(clean, "/") {
				if part == ".." {
					return fmt.Errorf("repositories[%d].path must not traverse upward: %q", i, r.Path)
				}
			}
		}
		if strings.TrimSpace(r.GitHub) != "" {
			github := strings.TrimSpace(r.GitHub)
			parts := strings.Split(github, "/")
			if len(parts) != 2 || parts[0] == "" || parts[1] == "" || strings.ContainsAny(github, `@?#:`) {
				return fmt.Errorf("repositories[%d].github is invalid: %q", i, r.GitHub)
			}
		}
	}
	return nil
}

func resolveRepoPath(workspaceRoot, repositoryRoot string, r *ManifestRepo) string {
	if r.Path != "" {
		cleanPath := strings.ReplaceAll(strings.TrimSpace(r.Path), `\`, "/")
		cleanPath = strings.TrimLeft(cleanPath, "/")
		if len(cleanPath) >= 2 && cleanPath[1] == ':' {
			cleanPath = strings.TrimLeft(cleanPath[2:], "/")
		}
		cleanPath = filepath.FromSlash(filepath.Clean(cleanPath))
		if cleanPath == "" || cleanPath == "." {
			return filepath.Join(workspaceRoot, r.Name)
		}
		target := filepath.Clean(filepath.Join(repositoryRoot, cleanPath))
		rel, err := filepath.Rel(repositoryRoot, target)
		if err != nil || strings.HasPrefix(rel, "..") || rel == "." {
			return filepath.Join(repositoryRoot, filepath.Base(cleanPath))
		}
		return target
	}
	return filepath.Join(workspaceRoot, r.Name)
}

func inspectRepo(ctx context.Context, repoPath string, r *ManifestRepo, org string) RepoStatus {
	select {
	case <-ctx.Done():
		return RepoStatus{Repo: r.Name, Profile: r.Profile, Status: StatusMissing}
	default:
	}

	gitDir := filepath.Join(repoPath, ".git")
	info, err := os.Stat(gitDir)
	if err != nil || (!info.IsDir() && !isGitDirFile(gitDir)) {
		return RepoStatus{
			Repo:           r.Name,
			Profile:        r.Profile,
			Status:         StatusMissing,
			Branch:         "MISSING",
			Head:           "-",
			DirtyCount:     0,
			RemoteURL:      "-",
			ExpectedRemote: expectedRemote(r.GitHub),
			RemoteMatch:    false,
			BranchMatch:    false,
			ManifestBranch: r.DefaultBranch,
			Port:           portValue(r.Port),
			Path:           repoPath,
		}
	}

	repo, err := openRepository(repoPath)
	if err != nil {
		return RepoStatus{
			Repo:           r.Name,
			Profile:        r.Profile,
			Status:         StatusMissing,
			Branch:         "MISSING",
			Head:           "-",
			DirtyCount:     0,
			RemoteURL:      "-",
			ExpectedRemote: expectedRemote(r.GitHub),
			RemoteMatch:    false,
			BranchMatch:    false,
			ManifestBranch: r.DefaultBranch,
			Port:           portValue(r.Port),
			Path:           repoPath,
		}
	}

	var branchName string
	var shortHead string
	var isUnborn bool

	headRef, err := repo.Head()
	if err != nil {
		if errors.Is(err, plumbing.ErrReferenceNotFound) {
			isUnborn = true
			branchName = "UNBORN"
			shortHead = "unborn"
		} else {
			branchName = "ERROR"
			shortHead = "-"
		}
	} else {
		branchName = headRef.Name().Short()
		if headRef.Name().IsRemote() {
			branchName = "HEAD"
		} else if headRef.Hash() == (plumbing.Hash{}) {
			isUnborn = true
			branchName = "UNBORN"
			shortHead = "unborn"
		} else {
			shortHead = headRef.Hash().String()[:7]
		}
	}

	wt, err := repo.Worktree()
	var dirtyCount int
	if err == nil {
		status, err := wt.Status()
		if err == nil {
			for _, s := range status {
				if s.Worktree != git.Unmodified || s.Staging != git.Unmodified {
					dirtyCount++
				}
			}
		}
	}

	remoteURL := "-"
	remotes, _ := repo.Remotes()
	for _, remote := range remotes {
		if remote.Config().Name == "origin" && len(remote.Config().URLs) > 0 {
			remoteURL = remote.Config().URLs[0]
			break
		}
	}

	redactedRemote := redactRemoteURL(remoteURL)
	expected := expectedRemote(r.GitHub)
	remoteMatch := normalizeRemote(remoteURL) == normalizeRemote(expected)
	branchMatch := false
	if branchName != "ERROR" {
		if isUnborn {
			if r.DefaultBranch == "" && branchName == "UNBORN" {
				branchMatch = true
			} else if r.DefaultBranch != "" && strings.EqualFold(branchName, r.DefaultBranch) {
				branchMatch = true
			}
		} else {
			branchMatch = strings.EqualFold(branchName, r.DefaultBranch)
		}
	}

	var status Status
	if !remoteMatch || !branchMatch || branchName == "ERROR" {
		status = StatusMismatch
	} else if dirtyCount > 0 {
		status = StatusDirty
	} else {
		status = StatusClean
	}

	return RepoStatus{
		Repo:           r.Name,
		Profile:        r.Profile,
		Status:         status,
		Branch:         branchName,
		Head:           shortHead,
		DirtyCount:     dirtyCount,
		RemoteURL:      redactedRemote,
		ExpectedRemote: expected,
		RemoteMatch:    remoteMatch,
		BranchMatch:    branchMatch,
		ManifestBranch: r.DefaultBranch,
		Port:           portValue(r.Port),
		Path:           repoPath,
	}
}

// openRepository opens a repository, supporting both a regular .git directory
// and a .git file pointer used by linked worktrees (gitdir: <path>).
func openRepository(repoPath string) (*git.Repository, error) {
	return git.PlainOpenWithOptions(repoPath, &git.PlainOpenOptions{EnableDotGitCommonDir: true})
}

func isGitDirFile(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	content := strings.TrimSpace(string(data))
	return strings.HasPrefix(content, "gitdir:")
}

func portValue(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func discoverOrphans(ctx context.Context, workspaceRoot, repositoryRoot string, declaredPaths map[string]bool) []RepoStatus {
	var orphans []RepoStatus
	seen := make(map[string]bool)

	scanDir := func(root string) {
		entries, err := os.ReadDir(root)
		if err != nil {
			return
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			select {
			case <-ctx.Done():
				return
			default:
			}
			dirPath := filepath.Join(root, entry.Name())
			gitDir := filepath.Join(dirPath, ".git")
			info, err := os.Stat(gitDir)
			if err != nil || (!info.IsDir() && !isGitDirFile(gitDir)) {
				continue
			}
			normPath := strings.ToLower(filepath.Clean(dirPath))
			if declaredPaths[normPath] || seen[normPath] {
				continue
			}
			seen[normPath] = true

			repo, err := openRepository(dirPath)
			if err != nil {
				continue
			}

			headRef, err := repo.Head()
			branch := "HEAD"
			head := "unborn"
			if err == nil {
				branch = headRef.Name().Short()
				if headRef.Name().IsRemote() {
					branch = "HEAD"
				}
				head = headRef.Hash().String()[:7]
				if headRef.Hash() == (plumbing.Hash{}) {
					branch = "UNBORN"
					head = "unborn"
				}
			}

			remoteURL := "-"
			remotes, _ := repo.Remotes()
			for _, remote := range remotes {
				if remote.Config().Name == "origin" && len(remote.Config().URLs) > 0 {
					remoteURL = remote.Config().URLs[0]
					break
				}
			}

			wt, _ := repo.Worktree()
			dirtyCount := 0
			if wt != nil {
				if status, err := wt.Status(); err == nil {
					for _, s := range status {
						if s.Worktree != git.Unmodified || s.Staging != git.Unmodified {
							dirtyCount++
						}
					}
				}
			}

			orphans = append(orphans, RepoStatus{
				Repo:           entry.Name(),
				Profile:        "orphan",
				Status:         StatusOrphan,
				Branch:         branch,
				Head:           head,
				DirtyCount:     dirtyCount,
				RemoteURL:      redactRemoteURL(remoteURL),
				ExpectedRemote: "-",
				RemoteMatch:    false,
				BranchMatch:    false,
				ManifestBranch: "-",
				Port:           0,
				Path:           dirPath,
			})
		}
	}

	scanDir(workspaceRoot)

	parentDirs := make(map[string]bool)
	for path := range declaredPaths {
		parent := filepath.Dir(path)
		parentDirs[parent] = true
	}
	for parent := range parentDirs {
		scanDir(parent)
	}

	sort.Slice(orphans, func(i, j int) bool {
		return strings.Compare(orphans[i].Repo, orphans[j].Repo) < 0
	})

	return orphans
}

func buildWorkspaceStatus(m *Manifest, repos []RepoStatus) WorkspaceStatus {
	summary := SummaryCounts{Total: len(repos)}
	for _, r := range repos {
		switch r.Status {
		case StatusClean:
			summary.Clean++
		case StatusDirty:
			summary.Dirty++
		case StatusMissing:
			summary.Missing++
		case StatusMismatch:
			summary.Mismatch++
		case StatusOrphan:
			summary.Orphan++
		}
	}

	return WorkspaceStatus{
		SchemaVersion: "1.0",
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		Workspace:     m.Workspace,
		Organization:  m.Organization,
		Repositories:  repos,
		Summary:       summary,
	}
}
