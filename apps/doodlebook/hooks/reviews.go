package hooks

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	git "github.com/ganigeorgiev/go-git/v6"
	"github.com/ganigeorgiev/go-git/v6/plumbing"
	"github.com/ganigeorgiev/go-git/v6/plumbing/object"
)

const noAutoincrementReviewKey = "@noAutoincrementReview"

type reviewFileDiff struct {
	Path string `json:"path"`
	Patch string `json:"patch"`
}

// Reviews registers code review behaviors: auto-increment ids, workflow
// triggers and the diff/merge HTTP endpoints.
func Reviews(app core.App) {
	autoincrementReviewId(app)
	reviewWorkflowTriggers(app)

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		apiGroup := se.Router.Group("/api/reviews")

		apiGroup.GET("/{reviewId}/diff", func(e *core.RequestEvent) error {
			if !isReviewVisible(e) {
				return e.NotFoundError("Missing or invalid review", nil)
			}
			changes, err := compareBranchesDiff(e.App, e.Request.PathValue("reviewId"))
			if err != nil {
				return e.InternalServerError("Failed to compute review diff", err)
			}
			return e.JSON(http.StatusOK, changes)
		})

		apiGroup.POST("/{reviewId}/merge", func(e *core.RequestEvent) error {
			if e.Auth == nil || (!e.Auth.IsSuperuser() && !isMaintainer(e.App, e.Auth.Id)) {
				return e.ForbiddenError("Only maintainers can merge reviews.", nil)
			}
			reviewId := e.Request.PathValue("reviewId")
			mergeCommit, err := mergeReview(e.App, reviewId, e.Auth.Id)
			if err != nil {
				return e.BadRequestError("Failed to merge review", err)
			}
			return e.JSON(http.StatusOK, map[string]any{
				"status":      "merged",
				"mergeCommit": mergeCommit,
			})
		})

		return se.Next()
	})
}

func isMaintainer(app core.App, userId string) bool {
	_, err := app.FindFirstRecordByData("maintainers", "user", userId)
	return err == nil
}

func isReviewVisible(e *core.RequestEvent) bool {
	review, err := e.App.FindRecordById("reviews", e.Request.PathValue("reviewId"))
	if err != nil {
		return false
	}
	if e.Auth != nil && (e.Auth.IsSuperuser() || isMaintainer(e.App, e.Auth.Id)) {
		return true
	}
	repo, err := e.App.FindRecordById("repositories", review.GetString("repository"))
	if err != nil {
		return false
	}
	return !repo.GetBool("private")
}

func autoincrementReviewId(app core.App) {
	app.OnRecordCreate("reviews").Bind(&hook.Handler[*core.RecordEvent]{
		Priority: 999,
		Func: func(e *core.RecordEvent) error {
			if e.Record.GetBool(noAutoincrementReviewKey) {
				return e.Next()
			}
			projectId := e.Record.GetString("project")
			project, err := e.App.FindRecordById("projects", projectId)
			if err != nil {
				return errors.New("missing or invalid project")
			}
			next := project.GetInt("reviewsCounter") + 1
			project.Set("reviewsCounter", next)
			if err := e.App.Save(project); err != nil {
				return fmt.Errorf("failed to increment project's reviewsCounter: %w", err)
			}
			e.Record.Set("id", project.Id+"-"+strconv.Itoa(next))
			return e.Next()
		},
	})
}

func reviewWorkflowTriggers(app core.App) {
	app.OnRecordAfterCreateSuccess("reviews").BindFunc(func(e *core.RecordEvent) error {
		EmitWorkflowEvent(e.App, "review_created", map[string]any{
			"reviewId":     e.Record.Id,
			"project":      e.Record.GetString("project"),
			"repository":   e.Record.GetString("repository"),
			"author":       e.Record.GetString("author"),
			"sourceBranch": e.Record.GetString("sourceBranch"),
			"targetBranch": e.Record.GetString("targetBranch"),
			"title":        e.Record.GetString("title"),
			"linkedTask":   e.Record.GetString("linkedTask"),
		})
		return e.Next()
	})
}

func openReviewGitRepo(app core.App, review *core.Record) (*git.Repository, error) {
	repo, err := app.FindRecordById("repositories", review.GetString("repository"))
	if err != nil {
		return nil, fmt.Errorf("missing or invalid repository: %w", err)
	}
	if repo.GetString("project") != review.GetString("project") {
		return nil, errors.New("review repository is from a different project")
	}
	return git.PlainOpen(filepath.Join(RepositoriesDir(app), repo.Id))
}

func resolveBranchCommit(gitRepo *git.Repository, branch string) (*object.Commit, error) {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return nil, errors.New("missing branch name")
	}

	refName := plumbing.ReferenceName("refs/heads/" + branch)
	if ref, err := gitRepo.Reference(refName, true); err == nil {
		return gitRepo.CommitObject(ref.Hash())
	}

	// fall back to resolving an arbitrary revision (short hash, tag, etc.)
	rev, err := safeRevision(branch)
	if err != nil {
		return nil, err
	}
	hash, err := gitRepo.ResolveRevision(rev)
	if err != nil {
		return nil, err
	}
	return gitRepo.CommitObject(*hash)
}

func compareBranchesDiff(app core.App, reviewId string) ([]reviewFileDiff, error) {
	review, err := app.FindRecordById("reviews", reviewId)
	if err != nil {
		return nil, err
	}

	gitRepo, err := openReviewGitRepo(app, review)
	if err != nil {
		return nil, err
	}
	defer gitRepo.Close()

	targetCommit, err := resolveBranchCommit(gitRepo, review.GetString("targetBranch"))
	if err != nil {
		return nil, fmt.Errorf("failed to resolve target branch: %w", err)
	}
	sourceCommit, err := resolveBranchCommit(gitRepo, review.GetString("sourceBranch"))
	if err != nil {
		return nil, fmt.Errorf("failed to resolve source branch: %w", err)
	}

	targetTree, err := targetCommit.Tree()
	if err != nil {
		return nil, err
	}
	sourceTree, err := sourceCommit.Tree()
	if err != nil {
		return nil, err
	}

	changes, err := object.DiffTree(targetTree, sourceTree)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()

	result := make([]reviewFileDiff, 0, len(changes))
	for _, change := range changes {
		patch, err := change.PatchContext(ctx)
		if err != nil {
			continue
		}
		var buf bytes.Buffer
		_ = patch.Encode(&buf)
		filePath := change.To.Name
		if filePath == "" {
			filePath = change.From.Name
		}
		result = append(result, reviewFileDiff{
			Path:  filePath,
			Patch: buf.String(),
		})
	}

	return result, nil
}

func mergeReview(app core.App, reviewId, userId string) (string, error) {
	review, err := app.FindRecordById("reviews", reviewId)
	if err != nil {
		return "", err
	}
	if review.GetString("status") != "open" {
		return "", errors.New("review is not open")
	}

	gitRepo, err := openReviewGitRepo(app, review)
	if err != nil {
		return "", err
	}
	defer gitRepo.Close()

	targetBranch := review.GetString("targetBranch")
	sourceBranch := review.GetString("sourceBranch")

	worktree, err := gitRepo.Worktree()
	if err != nil {
		return "", err
	}
	if err := worktree.Checkout(&git.CheckoutOptions{
		Branch: plumbing.ReferenceName("refs/heads/" + targetBranch),
	}); err != nil {
		return "", fmt.Errorf("failed to checkout target branch: %w", err)
	}

	sourceRef, err := gitRepo.Reference(plumbing.NewBranchReferenceName(sourceBranch), true)
	if err != nil {
		return "", fmt.Errorf("failed to resolve source branch: %w", err)
	}
	if err := gitRepo.Merge(*sourceRef, git.MergeOptions{Strategy: git.FastForwardMerge}); err != nil {
		return "", fmt.Errorf("merge failed (possible conflict or non-fast-forward): %w", err)
	}

	head, err := gitRepo.Head()
	if err != nil {
		return "", err
	}
	hash := head.Hash().String()

	review.Set("status", "merged")
	review.Set("mergeCommit", hash)
	review.Set("mergedBy", userId)
	review.Set("mergedAt", time.Now().UTC().Format(time.RFC3339))
	if err := app.Save(review); err != nil {
		return "", err
	}

	// link task references from the review description
	linkedTask := review.GetString("linkedTask")
	if linkedTask != "" {
		ProcessCommitTaskReferences(app, review.GetString("project"), review.GetString("repository"), hash, review.GetString("description"))
		task, err := app.FindRecordById("tasks", linkedTask)
		if err == nil {
			task.Set("status", "done")
			task.Set("commitRef", hash)
			_ = app.Save(task)
		}
	}

	EmitWorkflowEvent(app, "review_merged", map[string]any{
		"reviewId":     review.Id,
		"project":      review.GetString("project"),
		"repository":   review.GetString("repository"),
		"sourceBranch": sourceBranch,
		"targetBranch": targetBranch,
		"mergeCommit":  hash,
		"mergedBy":     userId,
		"linkedTask":   linkedTask,
	})

	return hash, nil
}

var _ = dbx.Params{}
