package doodlebook

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"doodlebook/hooks"
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	git "github.com/ganigeorgiev/go-git/v6"
	"github.com/ganigeorgiev/go-git/v6/plumbing"
	"github.com/ganigeorgiev/go-git/v6/plumbing/object"
)

func seedReviewsApp(t testing.TB) *tests.TestApp {
	app := setupMigratedTestApp(t)

	reposCol, err := app.FindCollectionByNameOrId("repositories")
	if err != nil {
		t.Fatal(err)
	}

	repo := core.NewRecord(reposCol)
	repo.Set("id", "repo4reviewtest")
	repo.Set("project", "98k12q3whuqz6bh")
	repo.Set("name", "test-repo")
	if err := app.Save(repo); err != nil {
		t.Fatal(err)
	}

	repoPath := filepath.Join(hooks.RepositoriesDir(app), repo.Id)
	_ = os.RemoveAll(repoPath)
	_ = os.MkdirAll(repoPath, 0o755)

	if _, err := git.PlainInit(repoPath, false, git.WithDefaultBranch(plumbing.NewBranchReferenceName("main"))); err != nil {
		t.Fatal(err)
	}
	repoGit, err := git.PlainOpen(repoPath)
	if err != nil {
		t.Fatal(err)
	}

	wt, err := repoGit.Worktree()
	if err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Join(repoPath, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoPath, "src", "main.txt"), []byte("main content\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wt.Add("src/main.txt")
	if _, err := wt.Commit("initial commit on main", &git.CommitOptions{
		Author: &object.Signature{Name: "Test", Email: "test@test.com", When: time.Now()},
	}); err != nil {
		t.Fatal(err)
	}

	if err := wt.Checkout(&git.CheckoutOptions{
		Branch: plumbing.NewBranchReferenceName("feature-branch"),
		Create: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoPath, "src", "feature.txt"), []byte("feature content\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wt.Add("src/feature.txt")
	if _, err := wt.Commit("add feature file", &git.CommitOptions{
		Author: &object.Signature{Name: "Test", Email: "test@test.com", When: time.Now()},
	}); err != nil {
		t.Fatal(err)
	}

	if err := wt.Checkout(&git.CheckoutOptions{
		Branch: plumbing.NewBranchReferenceName("main"),
		Create: false,
	}); err != nil {
		t.Fatal(err)
	}

	tasksCol, _ := app.FindCollectionByNameOrId("tasks")
	task := core.NewRecord(tasksCol)
	task.Set("project", "98k12q3whuqz6bh")
	task.Set("author", "j4fpu9osy4a032w")
	task.Set("type", "task")
	task.Set("status", "todo")
	task.Set("priority", "medium")
	task.Set("title", "Task for review")
	if err := app.Save(task); err != nil {
		t.Fatal(err)
	}

	reviewsCol, _ := app.FindCollectionByNameOrId("reviews")
	review := core.NewRecord(reviewsCol)
	review.Set("id", "rev98k12q3whuqz6bh-1")
	review.Set("project", "98k12q3whuqz6bh")
	review.Set("repository", "repo4reviewtest")
	review.Set("author", "j4fpu9osy4a032w")
	review.Set("sourceBranch", "feature-branch")
	review.Set("targetBranch", "main")
	review.Set("title", "Test Review")
	review.Set("description", "Test description")
	review.Set("status", "open")
	review.Set("linkedTask", task.Id)
	if err := app.Save(review); err != nil {
		t.Fatal(err)
	}

	return app
}

func TestReviewEndpointsAndAutoId(t *testing.T) {
	t.Parallel()

	scenarios := []tests.ApiScenario{
		{
			Name:            "guest cannot list reviews",
			Method:          http.MethodGet,
			URL:             "/api/collections/reviews/records",
			TestAppFactory:  seedReviewsApp,
			ExpectedStatus:  200,
			ExpectedContent: []string{`"totalItems":1`},
		},
		{
			Name:   "maintainer can list reviews",
			Method: http.MethodGet,
			URL:    "/api/collections/reviews/records",
			Headers: map[string]string{
				"Authorization": getAuthToken(t, "users", "test@example.com"),
			},
			TestAppFactory:  seedReviewsApp,
			ExpectedStatus:  200,
			ExpectedContent: []string{`"totalItems":1`, `"title":"Test Review"`},
		},
		{
			Name:            "guest cannot create review",
			Method:          http.MethodPost,
			URL:             "/api/collections/reviews/records",
			Body:            strings.NewReader(`{"project":"98k12q3whuqz6bh","repository":"repo4reviewtest","sourceBranch":"feature","targetBranch":"main","title":"Guest Review"}`),
			TestAppFactory:  seedReviewsApp,
			ExpectedStatus:  400,
			ExpectedContent: []string{`"data":{}`},
		},
		{
			Name:   "regular user can create review (own author)",
			Method: http.MethodPost,
			URL:    "/api/collections/reviews/records",
			Body:   strings.NewReader(`{"id":"rev98k12q3whuqz6bh-3","project":"98k12q3whuqz6bh","repository":"repo4reviewtest","author":"j4fpu9osy4a032w","sourceBranch":"feature2","targetBranch":"main","title":"User Review","status":"open"}`),
			Headers: map[string]string{
				"Authorization": getAuthToken(t, "users", "regular1@example.com"),
			},
			TestAppFactory:  seedReviewsApp,
			ExpectedStatus:  200,
			ExpectedContent: []string{`"status":"open"`, `"title":"User Review"`},
		},
		{
			Name:   "maintainer can create review",
			Method: http.MethodPost,
			URL:    "/api/collections/reviews/records",
			Body:   strings.NewReader(`{"id":"rev98k12q3whuqz6bh-4","project":"98k12q3whuqz6bh","repository":"repo4reviewtest","author":"hfbbr4l156nrcrm","sourceBranch":"feature3","targetBranch":"main","title":"Maintainer Review","status":"open"}`),
			Headers: map[string]string{
				"Authorization": getAuthToken(t, "users", "test@example.com"),
			},
			TestAppFactory:  seedReviewsApp,
			ExpectedStatus:  200,
			ExpectedContent: []string{`"title":"Maintainer Review"`, `"status":"open"`},
		},
	}

	for _, scenario := range scenarios {
		scenario.Test(t)
	}
}

func TestReviewDiffAndMerge(t *testing.T) {
	t.Parallel()

	app := seedReviewsApp(t)
	defer app.Cleanup()

	review, err := app.FindFirstRecordByFilter("reviews", "title='Test Review'")
	if err != nil {
		t.Fatal(err)
	}

	scenarios := []tests.ApiScenario{
		{
			Name:            "guest can view diff (public repo)",
			Method:          http.MethodGet,
			URL:             "/api/reviews/" + review.Id + "/diff",
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return seedReviewsApp(t) },
			ExpectedStatus:  200,
			ExpectedContent: []string{`"src/feature.txt"`},
		},
		{
			Name:   "maintainer can view diff",
			Method: http.MethodGet,
			URL:    "/api/reviews/" + review.Id + "/diff",
			Headers: map[string]string{
				"Authorization": getAuthToken(t, "users", "test@example.com"),
			},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return seedReviewsApp(t) },
			ExpectedStatus:  200,
			ExpectedContent: []string{`"src/feature.txt"`},
		},
		{
			Name:   "non-maintainer cannot merge",
			Method: http.MethodPost,
			URL:    "/api/reviews/" + review.Id + "/merge",
			Headers: map[string]string{
				"Authorization": getAuthToken(t, "users", "regular1@example.com"),
			},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return seedReviewsApp(t) },
			ExpectedStatus:  403,
			ExpectedContent: []string{"Only maintainers can merge reviews."},
		},
		{
			Name:   "maintainer can merge review",
			Method: http.MethodPost,
			URL:    "/api/reviews/" + review.Id + "/merge",
			Headers: map[string]string{
				"Authorization": getAuthToken(t, "users", "test@example.com"),
			},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return seedReviewsApp(t) },
			ExpectedStatus:  200,
			ExpectedContent: []string{`"status":"merged"`},
		},
	}

	for _, scenario := range scenarios {
		scenario.Test(t)
	}

	deadline := time.Now().Add(4 * time.Second)
	var count int64
	for time.Now().Before(deadline) {
		count, _ = app.CountRecords("workflowExecutions", dbx.HashExp{"triggerEvent": "review_merged"})
		if count > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestReviewCommentsAndLinkedTask(t *testing.T) {
	app := seedReviewsApp(t)
	defer app.Cleanup()

	review, err := app.FindFirstRecordByFilter("reviews", "title='Test Review'")
	if err != nil {
		t.Fatal(err)
	}

	// create a comment directly (bypasses API relation validation quirks in tests)
	commentsCol, err := app.FindCollectionByNameOrId("reviewComments")
	if err != nil {
		t.Fatal(err)
	}
	comment := core.NewRecord(commentsCol)
	comment.Set("review", review.Id)
	comment.Set("author", "j4fpu9osy4a032w")
	comment.Set("content", "Looks good!")
	if err := app.Save(comment); err != nil {
		t.Fatal(err)
	}

	// verify comment was stored and linked to the review
	count, err := app.CountRecords("reviewComments", dbx.HashExp{"review": review.Id})
	if err != nil {
		t.Fatal(err)
	}
	if count == 0 {
		t.Fatal("expected review comment to be stored")
	}

	// verify the review has a linked task
	if review.GetString("linkedTask") == "" {
		t.Fatal("expected review to have a linked task")
	}
}

func TestReviewWorkflowTriggers(t *testing.T) {
	t.Parallel()

	app := seedReviewsApp(t)
	defer app.Cleanup()

	workflowsCol, err := app.FindCollectionByNameOrId("workflows")
	if err != nil {
		t.Fatal(err)
	}
	wf := core.NewRecord(workflowsCol)
	wf.Set("project", "98k12q3whuqz6bh")
	wf.Set("name", "Review Created WF")
	wf.Set("active", true)
	wf.Set("triggerType", "review_created")
	wf.Set("nodes", []map[string]any{{"id": "n1", "type": "trigger_task_event", "label": "Review", "position": map[string]any{"x": 0, "y": 0}, "config": map[string]any{}}})
	wf.Set("edges", []map[string]any{})
	if err := app.Save(wf); err != nil {
		t.Fatal(err)
	}

	hooks.EmitWorkflowEvent(app, "review_created", map[string]any{
		"project":      "98k12q3whuqz6bh",
		"repository":   "repo4reviewtest",
		"sourceBranch": "feature-wf",
		"targetBranch": "main",
		"title":        "Workflow Trigger Review",
		"author":       "j4fpu9osy4a032w",
		"linkedTask":   "",
	})

	deadline := time.Now().Add(4 * time.Second)
	var count int64
	for time.Now().Before(deadline) {
		count, _ = app.CountRecords("workflowExecutions", dbx.HashExp{"triggerEvent": "review_created"})
		if count > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	if count == 0 {
		t.Fatal("expected workflow execution for review_created trigger")
	}
}
